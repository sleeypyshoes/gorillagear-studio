package hub

import (
	"context"
	"crypto/rand"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
)

// Some things an AI asks for wait here until a person says yes in Studio. The
// AI can't answer for them: what to do is fixed when it asks, the words are the
// hub's own, and its key doesn't open this part of the hub.

const (
	askFor   = 10 * time.Minute // how long a question stands
	keepFor  = time.Hour        // how long its answer can be asked for
	eachAsks = 3                // waiting at once, for each AI
	waitFor  = 20 * time.Second // how long check_request holds on for an answer
	didMost  = 20
)

// How a request is getting on, as the AI is told.
const (
	waiting = "waiting for the person"
	refused = "the person said no"
	expired = "nobody answered in time"
	doing   = "being done"
	done    = "done"
	failed  = "it didn't work"
)

type request struct {
	ID    string `json:"id"`
	By    string `json:"by"`
	What  string `json:"what"`
	Note  string `json:"note,omitempty"`
	Asked int64  `json:"asked"`
	// The page also offers to let this AI do what it is asked from now on. Not for what is asked about every time
	Always bool `json:"always,omitempty"`

	ai, state, key string
	result         any
	why            string
	do             func(context.Context) (any, error)
	over           chan struct{} // closed once there is nothing more to wait for
}

// deed is one line of what the AIs did lately.
type deed struct {
	By   string `json:"by"`
	What string `json:"what"`
	How  string `json:"how"`
	At   int64  `json:"at"`
}

type requests struct {
	mu    sync.Mutex
	all   []*request
	did   []deed
	now   func() time.Time
	still func(ai string) bool // whether that AI may still do things
}

func (q *requests) note(by, what, how string) {
	q.did = append([]deed{{by, what, how, q.now().UnixMilli()}}, q.did...)
	q.did = q.did[:min(len(q.did), didMost)]
}

func (q *requests) noted(by, what, how string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.note(by, what, how)
}

func (q *requests) lately() []deed {
	q.mu.Lock()
	defer q.mu.Unlock()
	return append([]deed{}, q.did...)
}

// tidy ends the questions nobody answered, and forgets old ones. The lock is held.
func (q *requests) tidy() {
	now := q.now()
	for _, r := range q.all {
		if r.state == waiting && (now.Sub(time.UnixMilli(r.Asked)) > askFor || !q.still(r.ai)) {
			r.state = expired
			close(r.over)
		}
	}
	q.all = slices.DeleteFunc(q.all, func(r *request) bool { return r.state != doing && now.Sub(time.UnixMilli(r.Asked)) > keepFor })
}

// ask puts a question to the person. The same one twice is one question.
func (q *requests) ask(who connect.AI, key, what, note string, do func(context.Context) (any, error)) (*request, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tidy()
	mine := 0
	for _, r := range q.all {
		if r.ai != who.ID || r.state != waiting {
			continue
		}
		if r.key == key {
			return r, nil
		}
		mine++
	}
	if mine >= eachAsks {
		return nil, mcp.Refusal("Several things are already waiting for the person's yes. Let them answer those first.")
	}
	r := &request{ID: strings.ToLower(rand.Text()[:12]), By: who.Name, What: what, Note: note, Asked: q.now().UnixMilli(),
		ai: who.ID, key: key, state: waiting, do: do, over: make(chan struct{})}
	q.all = append(q.all, r)
	return r, nil
}

func (q *requests) waiting() []request {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tidy()
	list := []request{}
	for _, r := range q.all {
		if r.state == waiting {
			list = append(list, request{ID: r.ID, By: r.By, What: r.What, Note: r.Note, Asked: r.Asked, Always: r.Always})
		}
	}
	return list
}

// offers marks a question as one that needn't be asked again.
func (q *requests) offers(id string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, r := range q.all {
		if r.ID == id {
			r.Always = true
		}
	}
}

// asker is the AI that asked, if the question needn't be asked again and still stands.
func (q *requests) asker(id string) string {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tidy()
	for _, r := range q.all {
		if r.ID == id && r.state == waiting && r.Always {
			return r.ai
		}
	}
	return ""
}

// answer is the person's yes or no. A yes does the thing, once.
func (q *requests) answer(id string, yes bool) error {
	q.mu.Lock()
	q.tidy()
	i := slices.IndexFunc(q.all, func(r *request) bool { return r.ID == id && r.state == waiting })
	if i < 0 {
		q.mu.Unlock()
		return problem(http.StatusConflict, "That isn't waiting any more.")
	}
	r := q.all[i]
	if !yes {
		r.state = refused
		q.note(r.By, r.What, "You said no")
		close(r.over)
		q.mu.Unlock()
		return nil
	}
	r.state = doing
	q.mu.Unlock()

	// It carries on if the page that said yes is closed.
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	result, err := r.do(ctx)

	q.mu.Lock()
	defer q.mu.Unlock()
	defer close(r.over)
	if err != nil {
		r.state, r.why = failed, "Something went wrong."
		var known mcp.Refusal
		if errors.As(err, &known) {
			r.why = known.Error()
		} else {
			log.Print(err)
		}
		q.note(r.By, r.What, "It didn’t work")
		return problem(http.StatusBadGateway, "%s", r.why)
	}
	r.state, r.result = done, result
	q.note(r.By, r.What, "You said yes")
	return nil
}

// check tells an AI how its own question is getting on, and holds on a while
// for an answer.
func (q *requests) check(ctx context.Context, who connect.AI, id string, hold time.Duration) (map[string]any, error) {
	q.mu.Lock()
	q.tidy()
	i := slices.IndexFunc(q.all, func(r *request) bool { return r.ID == id && r.ai == who.ID })
	if i < 0 {
		q.mu.Unlock()
		return nil, mcp.Refusal("There's no request with that id.")
	}
	r := q.all[i]
	q.mu.Unlock()
	select {
	case <-r.over:
	case <-ctx.Done():
	case <-time.After(hold):
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tidy()
	out := map[string]any{"request": r.ID, "what": r.What, "state": r.state}
	if r.result != nil {
		out["result"] = r.result
	}
	if r.why != "" {
		out["why"] = r.why
	}
	return out, nil
}
