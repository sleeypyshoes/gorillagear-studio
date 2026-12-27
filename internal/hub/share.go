package hub

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
)

const (
	meetEvery = 4 * time.Second
	meetLater = 20 * time.Second // when it didn't answer
	maxShared = 4 << 20
)

// Sharing says how it went with the other machine.
type Sharing struct {
	At    int64  `json:"at"` // when both last had the same, or 0
	Error string `json:"error,omitempty"`
}

// takeShared puts what the other machine knows with what this one does, and
// answers with the result.
func (h *Hub) takeShared(r *http.Request) (projects.Shared, error) {
	var theirs projects.Shared
	if json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxShared)).Decode(&theirs) != nil {
		return theirs, problem(http.StatusBadRequest, "That wasn't understood.")
	}
	if err := h.running().Meet(theirs); err != nil {
		return theirs, projectProblem(err)
	}
	go h.tellPrompter(context.Background())
	return h.running().Share()
}

// meet brings this machine and the linked one up to date with each other, in
// the background, while somebody looks at the projects.
func (h *Hub) meet() *Sharing {
	if h.snapshot().Link == "" {
		return nil
	}
	h.meetMu.Lock()
	defer h.meetMu.Unlock()
	if now := time.Now(); !h.meeting && now.After(h.meetNext) {
		h.meeting = true
		go func() {
			err := h.meetNow()
			h.meetMu.Lock()
			defer h.meetMu.Unlock()
			h.meeting, h.meetNext = false, time.Now().Add(meetEvery)
			if h.shared.Error = ""; err != nil {
				h.shared.Error, h.meetNext = err.Error(), time.Now().Add(meetLater)
				return
			}
			h.shared.At = time.Now().UnixMilli()
			go h.tellPrompter(context.Background())
		}()
	}
	s := h.shared
	return &s
}

func (h *Hub) meetNow() error {
	mine, err := h.running().Share()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), linkTimeout)
	defer cancel()
	var theirs projects.Shared
	if err := h.other(ctx, "POST", "/api/projects/shared", mine, &theirs); err != nil {
		return err
	}
	return projectProblem(h.running().Meet(theirs))
}
