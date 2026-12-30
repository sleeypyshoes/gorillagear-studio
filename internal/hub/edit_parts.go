package hub

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/timeline"
)

// A project's edit is put together from its recordings' own edits. This makes the ones that aren't there yet, waits for them,
// and then makes the project's.

const (
	pageWaits  = 3 * time.Second  // the page then shows how it is getting on
	aiWaits    = 40 * time.Second // an AI is told to come back
	mostEdits  = 2 * time.Hour    // for PiPrompter, which may have hours of clips to copy
	mostSyncs  = time.Hour        // for AnySync, which can't be asked how it is getting on
	workFailed = "failed"
)

var lookAtEdits = 2 * time.Second // shorter in tests

// editWork is a project's edit that waits for its recordings' own.
type editWork struct {
	Parts   []string `json:"parts"`           // the ones being waited for
	Whole   bool     `json:"whole,omitempty"` // they are all edited, and the project's own edit is being made of them
	Done    bool     `json:"done"`
	Problem string   `json:"problem,omitempty"`
	Report  *Edited  `json:"report,omitempty"`

	fresh bool
	ai    bool // an AI asked for it, and stopped waiting
	err   error
	over  chan struct{}
}

// unedited is a recording on this machine that has no edit of its own.
type unedited struct {
	id, part string
	shoot    shoots.Shoot
	stamp    string // PiPrompter's name for it. Without one, AnySync does it
	asked    time.Time
}

// toEdit finds the recordings that the next edit of a project needs and that have no edit of their own.
func (h *Hub) toEdit(id string, fresh bool) ([]unedited, error) {
	p, dirs, err := h.projectNow(id)
	if err != nil {
		return nil, err
	}
	at := map[string]shoots.Shoot{}
	for _, s := range h.recordings() {
		at[s.Dir] = s
	}
	var out []unedited
	for _, part := range choose(p, fresh || p.Edit == nil) {
		for _, rec := range part.Recordings {
			if dir := dirs[rec.ID]; dir != "" && !timeline.Has(dir) {
				out = append(out, unedited{id: rec.ID, part: part.Name, shoot: at[dir]})
			}
		}
	}
	return out, nil
}

func partsNamed(list []unedited) []string {
	names := []string{}
	for _, u := range list {
		if !slices.Contains(names, u.part) {
			names = append(names, u.part)
		}
	}
	return names
}

// toMake names the parts whose own edits would be made first. With prompter, only those that PiPrompter would make.
func (h *Hub) toMake(id string, fresh, prompter bool) []string {
	list, _ := h.toEdit(id, fresh)
	if prompter {
		list = slices.DeleteFunc(list, func(u unedited) bool { return byHand(u.shoot) })
	}
	return partsNamed(list)
}

// byHand says whether a folder of clips was copied in by somebody, so that PiPrompter knows nothing of it.
func byHand(s shoots.Shoot) bool { return s.Clips > 0 }

// beginEdit starts on the recordings that have no edit of their own. It returns nil if there are none, and the work that is
// under way already if there is some.
func (h *Hub) beginEdit(id string, fresh bool) (*editWork, error) {
	h.worksMu.Lock()
	defer h.worksMu.Unlock()
	if w := h.works[id]; w != nil && !w.Done {
		w.fresh = w.fresh || fresh
		return w, nil
	}
	list, err := h.toEdit(id, fresh)
	if err != nil {
		return nil, err
	}
	w := &editWork{Parts: partsNamed(list), fresh: fresh, over: make(chan struct{})}
	if len(list) == 0 {
		if w.Parts, w.Whole = h.takesAWhile(id, fresh), true; len(w.Parts) == 0 {
			delete(h.works, id)
			return nil, nil
		}
	}
	if h.works == nil {
		h.works = map[string]*editWork{}
	}
	h.works[id] = w
	go h.finishEdit(id, w, list)
	return w, nil
}

// waitForEdit gives the result, or says what is still being made.
func (h *Hub) waitForEdit(ctx context.Context, w *editWork, most time.Duration) (Edited, error) {
	select {
	case <-w.over:
	case <-ctx.Done():
	case <-time.After(most):
	}
	h.worksMu.Lock()
	defer h.worksMu.Unlock()
	if most == aiWaits {
		w.ai = !w.Done
	}
	if !w.Done {
		return Edited{Left: []LeftOut{}, Making: slices.Clone(w.Parts), Whole: w.Whole}, nil
	}
	return *w.Report, w.err
}

// untoldEdit is an edit that was finished after the AI that asked had stopped waiting.
func (h *Hub) untoldEdit(id string) *editWork {
	h.worksMu.Lock()
	defer h.worksMu.Unlock()
	w := h.works[id]
	if w == nil || !w.Done || !w.ai {
		return nil
	}
	w.ai = false
	return &editWork{Report: w.Report, err: w.err}
}

// editsNow is for the page.
func (h *Hub) editsNow() map[string]editWork {
	h.worksMu.Lock()
	defer h.worksMu.Unlock()
	out := map[string]editWork{}
	for id, w := range h.works {
		out[id] = editWork{Parts: slices.Clone(w.Parts), Whole: w.Whole, Done: w.Done, Problem: w.Problem, Report: w.Report}
	}
	return out
}

func (h *Hub) finishEdit(id string, w *editWork, list []unedited) {
	ctx, cancel := context.WithTimeout(context.Background(), mostEdits)
	defer cancel()
	go func() {
		select {
		case <-h.closed:
			cancel()
		case <-ctx.Done():
		}
	}()
	why := h.makeEdits(ctx, list, func(left []unedited) {
		h.worksMu.Lock()
		w.Parts = partsNamed(left)
		h.worksMu.Unlock()
	})
	h.worksMu.Lock()
	fresh := w.fresh
	h.worksMu.Unlock()
	if names := h.takesAWhile(id, fresh); len(names) > 0 {
		h.worksMu.Lock()
		w.Parts, w.Whole = names, true
		h.worksMu.Unlock()
	}
	report, err := h.joinEdit(ctx, id, fresh, why)
	h.worksMu.Lock()
	defer h.worksMu.Unlock()
	w.Done, w.Report, w.err = true, &report, err
	if err != nil {
		w.Problem = projectProblem(err).Error()
	}
	close(w.over)
}

// makeEdits has each recording's own edit made, and waits. It returns why one couldn't be, by the recording's id.
func (h *Hub) makeEdits(ctx context.Context, list []unedited, tell func([]unedited)) map[string]string {
	why := map[string]string{}
	list = slices.DeleteFunc(list, func(u unedited) bool { return byHand(u.shoot) && h.askSync(ctx, u, why) != nil })
	if slices.ContainsFunc(list, func(u unedited) bool { return !byHand(u.shoot) }) {
		h.openPrompter(ctx)
		stamps := h.stamps(ctx)
		for i := range list {
			if !byHand(list[i].shoot) {
				list[i].stamp = stamps[filepath.Clean(list[i].shoot.Dir)]
			}
		}
	}
	list = slices.DeleteFunc(list, func(u unedited) bool {
		if byHand(u.shoot) {
			return false
		}
		if u.stamp == "" {
			if u.shoot.Status == shoots.Working {
				why[u.id] = "The prompter that recorded it is still working on it."
				return true
			}
			// Filmed with a prompter, but not this machine's: AnySync can do it if there are pictures
			if len(u.shoot.Devices) > 0 {
				return h.askSync(ctx, u, why) != nil
			}
			why[u.id] = "The prompter on this machine doesn’t have it."
			return true
		}
		var now jobsNow
		if h.app(ctx, thePrompter, "GET", "/jobs", nil, &now) == nil && now.atWork(u.stamp) {
			return false // it is on its way already
		}
		if err := h.app(ctx, thePrompter, "POST", "/jobs", object{"stamp": u.stamp, "stage": "conform"}, nil); err != nil {
			why[u.id] = err.Error()
			return true
		}
		return false
	})
	for i := range list {
		list[i].asked = time.Now()
	}
	for len(list) > 0 {
		tell(list)
		select {
		case <-ctx.Done():
			for _, u := range list {
				why[u.id] = "It was taking too long."
			}
			return why
		case <-time.After(lookAtEdits):
		}
		var now jobsNow
		reached := h.app(ctx, thePrompter, "GET", "/jobs", nil, &now) == nil
		list = slices.DeleteFunc(list, func(u unedited) bool {
			if u.stamp == "" {
				if timeline.Has(u.shoot.Dir) {
					return true
				}
				if time.Since(u.asked) > mostSyncs {
					why[u.id] = "AnySync hasn’t made its timeline."
					return true
				}
				return false
			}
			over, wrong := now.finished(u.stamp)
			if !reached || !over {
				return false
			}
			if wrong != "" {
				why[u.id] = wrong
			}
			return true
		})
	}
	return why
}

// askSync has AnySync make a recording's timeline. One it was asked for a moment ago is waited for.
func (h *Hub) askSync(ctx context.Context, u unedited, why map[string]string) error {
	err := h.startSync(ctx, u.shoot)
	if errors.Is(err, errJustSynced) {
		return nil
	}
	if err != nil {
		why[u.id] = err.Error()
	}
	return err
}

// openPrompter starts PiPrompter without a window, if it is on this machine and isn't open.
func (h *Hub) openPrompter(ctx context.Context) {
	h.starting.Lock()
	defer h.starting.Unlock()
	h.forgetApps()
	if a, ok := find(h.Apps(ctx), thePrompter); ok && a.Installed {
		h.startQuietly(ctx, a) // what couldn't be done is said for each recording
	}
}

// jobsNow is what PiPrompter says about the work on its recordings.
type jobsNow struct {
	Jobs []struct {
		Stamp  string `json:"stamp"`
		Stages map[string]struct {
			State   string   `json:"state"`
			Asked   bool     `json:"asked"`
			Waits   []string `json:"waits"`
			Message string   `json:"message"`
		} `json:"stages"`
	} `json:"jobs"`
}

func (n jobsNow) atWork(stamp string) bool {
	for _, j := range n.Jobs {
		if e := j.Stages["conform"]; j.Stamp == stamp {
			return e.State == "running" || e.State == "waiting" && e.Asked && len(e.Waits) == 0
		}
	}
	return false
}

// finished says whether a recording's edit is over, and what went wrong if it isn't there.
func (n jobsNow) finished(stamp string) (bool, string) {
	for _, j := range n.Jobs {
		if j.Stamp != stamp {
			continue
		}
		if e := j.Stages["conform"]; e.State == "done" || e.State == "skipped" {
			return true, clean(e.Message)
		}
		for _, stage := range []string{"ingest", "conform"} {
			s := j.Stages[stage]
			switch {
			case s.State == workFailed && s.Message != "":
				return true, clean(s.Message)
			case s.State == workFailed:
				return true, "PiPrompter couldn’t make its edit."
			case s.State == "waiting" && len(s.Waits) > 0:
				if s.Message != "" {
					return true, clean(s.Message)
				}
				return true, "It waits for the camera’s clips."
			}
		}
		return false, ""
	}
	return true, "The prompter doesn’t have it any more."
}
