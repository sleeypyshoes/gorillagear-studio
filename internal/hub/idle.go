package hub

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// With Studio's window closed, the parts it started for its sections close too. One that is busy, or that another device has a
// page of open, stays until it isn't.

const (
	idleAfter   = 3 * time.Minute  // a page asks every two seconds while it is looked at
	aiIdleAfter = 30 * time.Minute // an AI only asks when the person says something
)

// lastSeen is when a page last asked how things are, and which parts were started for one.
type lastSeen struct {
	mu    sync.Mutex
	at    time.Time
	parts []string
	ai    time.Time // when an AI last used a tool
}

// usedByAI keeps what was opened for an AI open while it is still at work, with no window of Studio there.
func (s *lastSeen) usedByAI() {
	s.mu.Lock()
	s.ai = time.Now()
	s.mu.Unlock()
}

// inUse says whether a page or an AI has been there lately.
func (s *lastSeen) inUse() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.at) < idleAfter || time.Since(s.ai) < aiIdleAfter
}

func (s *lastSeen) page() {
	s.mu.Lock()
	s.at = time.Now()
	s.mu.Unlock()
}

func (s *lastSeen) started(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.Contains(s.parts, id) {
		s.parts = append(s.parts, id)
	}
}

func (s *lastSeen) within(d time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.at) < d
}

// SeenWithin waits for a page to be there.
func (h *Hub) SeenWithin(most time.Duration) bool {
	for until := time.Now().Add(most); time.Now().Before(until); time.Sleep(200 * time.Millisecond) {
		if h.seen.within(most) {
			return true
		}
	}
	return false
}

func (h *Hub) tend(stop <-chan struct{}) {
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
			h.settleInterview()
			if h.podcast.recording() {
				h.podcastNow(context.Background()) // it goes on if the prompter was started again, with nobody looking
			}
			if !h.seen.inUse() && !h.updating.busy() {
				h.closeIdle()
			}
		}
	}
}

func (h *Hub) closeIdle() {
	h.seen.mu.Lock()
	parts := slices.Clone(h.seen.parts)
	h.seen.mu.Unlock()
	if len(parts) == 0 {
		return
	}
	ctx := context.Background()
	h.forgetApps()
	var left []string
	for _, a := range h.Apps(ctx) {
		if !a.Running || !slices.Contains(parts, a.ID) {
			continue
		}
		if a.ID == cameras && h.lending() { // another machine looks through one of them
			left = append(left, a.ID)
			continue
		}
		if busy, understood := suite.Quit(ctx, a, false, true); busy != "" || !understood {
			left = append(left, a.ID)
		}
	}
	h.seen.mu.Lock()
	h.seen.parts = left
	h.seen.mu.Unlock()
}
