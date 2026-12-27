package hub

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/edits"
	"github.com/sleeypyshoes/gorillagear-studio/internal/postiz"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Postiz takes the finished videos as drafts, for people who use it. Its key is
// kept with the AIs' keys, and only this machine sends anything there.

const (
	postizID   = "postiz"
	postizFile = "postiz.json"
	channelsOK = time.Minute // how long its list of channels is believed
)

type postizKept struct {
	Version int               `json:"version"`
	URL     string            `json:"url"`
	Choose  map[string]string `json:"choose,omitempty"` // which channel, where a place has more than one
}

type sending struct {
	one sync.Mutex // one lot of videos at a time

	mu       sync.Mutex
	asking   bool
	at       time.Time
	of       postiz.Client
	channels []postiz.Channel
	problem  string
}

type postizState struct {
	On       bool              `json:"on"`
	Here     bool              `json:"here"` // it can be set up from this page
	Looked   bool              `json:"looked"`
	Channels []postiz.Channel  `json:"channels"`
	Choose   map[string]string `json:"choose"`
	Problem  string            `json:"problem,omitempty"`
	Site     string            `json:"site"`
}

func (h *Hub) postizKept() (k postizKept, err error) {
	f, err := os.Open(filepath.Join(h.Dir, postizFile))
	if errors.Is(err, fs.ErrNotExist) {
		return postizKept{Version: 1, URL: postiz.Cloud}, nil
	}
	if err != nil {
		return k, err
	}
	defer f.Close()
	if err = suite.ReadJSON(f, &k); err == nil && k.Version > 1 {
		err = errors.New(postizFile + " was made by a newer version. Update the hub")
	}
	return k, err
}

func (h *Hub) keepPostiz(k postizKept) error {
	k.Version = 1
	raw, err := json.MarshalIndent(k, "", "  ")
	if err != nil {
		return err
	}
	return suite.WriteFile(filepath.Join(h.Dir, postizFile), raw)
}

// postizClient has no key when Postiz isn't set up.
func (h *Hub) postizClient() (postiz.Client, postizKept, error) {
	k, err := h.postizKept()
	if err != nil {
		return postiz.Client{}, k, err
	}
	key, err := h.aiStore().Key(postizID)
	return postiz.Client{URL: k.URL, Key: key}, k, err
}

func (h *Hub) postizState(r *http.Request) postizState {
	c, k, err := h.postizClient()
	st := postizState{On: c.Key != "", Here: isLocal(r), Channels: []postiz.Channel{}, Choose: map[string]string{}, Site: postiz.Site}
	if err != nil {
		st.Problem = sentence(err) + "."
		return st
	}
	if !st.On {
		return st
	}
	if k.URL != postiz.Cloud {
		st.Site = strings.TrimSuffix(k.URL, "/api")
	}
	if k.Choose != nil {
		st.Choose = k.Choose
	}
	s := &h.drafts
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.of != c {
		s.of, s.at, s.channels, s.problem = c, time.Time{}, nil, ""
	}
	if !s.asking && time.Since(s.at) > channelsOK {
		s.asking = true
		go func() {
			list, err := c.Channels(context.Background())
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.asking = false; s.of != c {
				return
			}
			s.at, s.problem = time.Now(), ""
			if err != nil {
				s.problem = err.Error()
				return
			}
			s.channels = list
		}()
	}
	st.Looked, st.Problem = !s.at.IsZero(), s.problem
	st.Channels = append(st.Channels, s.channels...)
	return st
}

// linkPostiz tries a key before it keeps it.
func (h *Hub) linkPostiz(r *http.Request) error {
	var ask struct {
		Key, URL string
		Forget   bool
	}
	if err := body(r, &ask); err != nil {
		return err
	}
	if ask.Forget {
		return h.aiStore().SetKey(postizID, "")
	}
	at, err := postiz.CleanURL(ask.URL)
	if err != nil {
		return err
	}
	key := strings.TrimSpace(ask.Key)
	if key == "" {
		return postiz.Problem("Paste your Postiz key first.")
	}
	if strings.ContainsFunc(key, func(c rune) bool { return c <= ' ' || c > '~' }) {
		return postiz.Problem("That doesn’t look like a key. Copy it again, on its own.")
	}
	if _, err := (postiz.Client{URL: at, Key: key}).Channels(r.Context()); err != nil {
		return err
	}
	if err := h.keepPostiz(postizKept{URL: at}); err != nil {
		return err
	}
	return h.aiStore().SetKey(postizID, key)
}

func (h *Hub) choosePostiz(place, channel string) error {
	if !slices.Contains(edits.Places, place) || len(channel) > 100 {
		return problem(http.StatusBadRequest, "That wasn't understood.")
	}
	k, err := h.postizKept()
	if err != nil {
		return err
	}
	if k.Choose == nil {
		k.Choose = map[string]string{}
	}
	k.Choose[place] = channel
	return h.keepPostiz(k)
}

// channelsFor finds where a video goes. A place that isn't in Postiz is left
// for the person to do by hand.
func channelsFor(v edits.Video, list []postiz.Channel, choose map[string]string) ([]postiz.Channel, error) {
	to := []postiz.Channel{}
	for _, place := range v.Post.Places {
		here := []postiz.Channel{}
		for _, c := range list {
			if c.Place == place {
				here = append(here, c)
			}
		}
		if i := slices.IndexFunc(here, func(c postiz.Channel) bool { return c.ID == choose[place] }); i >= 0 {
			here = here[i : i+1]
		}
		if len(here) > 1 {
			return nil, edits.Problem("You have more than one " + place + " in Postiz. Choose which first.")
		}
		to = append(to, here...)
	}
	return to, nil
}

// canSend is also true of one that is there already, once the person has
// approved it again since.
func canSend(v *edits.Video) bool {
	return v.Approved != 0 && v.State == edits.Made && !v.Old && v.Posted == 0 && v.Approved > v.Sent
}

// sendDrafts puts the videos that are made in Postiz. Only the person starts it.
func (h *Hub) sendDrafts(ctx context.Context, e edits.Edit, only string) error {
	c, k, err := h.postizClient()
	if err != nil {
		return err
	}
	if c.Key == "" {
		return edits.Problem("Connect Postiz first.")
	}
	list, err := c.Channels(ctx)
	if err != nil {
		return err
	}
	some := false
	err = h.edits.Change(e.ID, func(e *edits.Edit) error {
		for i := range e.Videos {
			v := &e.Videos[i]
			if only != "" && v.ID != only || !canSend(v) || v.Sending == edits.Waiting || v.Sending == edits.Making {
				continue
			}
			to, err := channelsFor(*v, list, k.Choose)
			if err != nil {
				return err
			}
			if len(to) > 0 {
				v.Sending, v.SendWhy, v.SendPercent, some = edits.Waiting, "", 0, true
			}
		}
		if !some {
			return edits.Problem("There’s nothing to send: the videos aren’t made, are there already, or go somewhere that isn’t connected in Postiz.")
		}
		return nil
	})
	if err == nil {
		go h.sendWaiting(e.ID, c, list, k.Choose)
	}
	return err
}

func (h *Hub) sendWaiting(id string, c postiz.Client, list []postiz.Channel, choose map[string]string) {
	h.drafts.one.Lock()
	defer h.drafts.one.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-h.closed:
			cancel()
		case <-ctx.Done():
		}
	}()
	for ctx.Err() == nil {
		var v edits.Video
		h.edits.Change(id, func(e *edits.Edit) error {
			for i := range e.Videos {
				if now := &e.Videos[i]; now.Sending == edits.Waiting {
					if !canSend(now) { // it can be taken back while it waits
						now.Sending = ""
						continue
					}
					now.Sending = edits.Making
					v = *now
					return nil
				}
			}
			return nil
		})
		if v.ID == "" {
			return
		}
		began := time.Now().UnixMilli()
		to, err := channelsFor(v, list, choose)
		if err == nil {
			err = c.Send(ctx, postiz.Draft{File: v.File, Title: v.Post.Title, Words: v.Post.Words, Tags: v.Post.Tags, Channels: to}, func(percent int) {
				h.edits.Change(id, func(e *edits.Edit) error {
					if v := e.Video(v.ID); v != nil {
						v.SendPercent = min(99, percent)
					}
					return nil
				})
			})
		}
		h.edits.Change(id, func(e *edits.Edit) error {
			now := e.Video(v.ID)
			if now == nil {
				return nil
			}
			if now.Sending = ""; err != nil {
				now.Sending, now.SendWhy = edits.Failed, err.Error()
				return nil
			}
			now.Sent, now.SentTo = began, nil
			for _, c := range to {
				now.SentTo = append(now.SentTo, c.Place)
			}
			e.Did("", "Sent “"+now.Name+"” to Postiz as a draft", time.Now())
			return nil
		})
	}
}
