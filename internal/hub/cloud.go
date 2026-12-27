package hub

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// The projects can be kept in the person's own cloud, so that every device
// they sign in on has the same ones, wherever it is. Each device keeps one
// small file there of what it knows and reads the other devices' files; what
// it reads is joined as a linked machine's is, the later change to each thing
// winning. PiPrompter holds the sign-in and carries the files (its cloud.py):
// this only says what this machine knows and takes in what the others do.

const (
	cloudEvery = 30 * time.Second // between looks while nothing here has changed
	cloudSoon  = 3 * time.Second  // after a change here, so it is up before the lid is shut
	cloudLater = time.Minute      // when it didn't work
	// while a recording is going up, so the page soon says it is all there
	cloudWhileSending = 5 * time.Second
	cloudMost         = 16 << 20 // every other device's file together
)

// Cloud says how it stands with the cloud, for the pages.
type Cloud struct {
	On      bool     `json:"on"`
	At      int64    `json:"at"`                // when the cloud last had ours and we had the others', or 0
	Error   string   `json:"error,omitempty"`   // why the last look didn't work
	Devices []string `json:"devices,omitempty"` // the other devices whose projects are in the cloud, by name
	// What this machine filmed and hasn't edited, on its way to the cloud for
	// another device to take over. Nil with a prompter that doesn't send any.
	Shoots *CloudShoots `json:"shoots,omitempty"`
}

// CloudShoots is how far the recordings have got, as PiPrompter says it.
type CloudShoots struct {
	Sending string `json:"sending"` // the name of the one going up now
	Waiting int    `json:"waiting"` // how many follow it
	Up      int    `json:"up"`      // how many are whole in the cloud
	Problem string `json:"problem"`
}

type cloudOther struct {
	Device string          `json:"device"`
	Name   string          `json:"name"`
	Shared projects.Shared `json:"shared"`
}

// cloudDevice is the name this machine's file has in the cloud: made once, and kept.
func (h *Hub) cloudDevice() (string, error) {
	s := h.snapshot()
	if s.CloudDevice != "" {
		return s.CloudDevice, nil
	}
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.settings.CloudDevice == "" {
		next := h.settings
		next.CloudDevice = "d-" + hex.EncodeToString(b)
		if err := suite.WriteJSON(h.settingsPath(), next); err != nil {
			return "", problem(500, "The setting couldn't be saved. Is the disk full?")
		}
		h.settings = next
	}
	return h.settings.CloudDevice, nil
}

// cloud brings this machine and the cloud up to date with each other, in the
// background, while somebody looks at the projects. Null when it is off.
func (h *Hub) cloud() *Cloud {
	if !h.snapshot().Cloud {
		return nil
	}
	mine, err := h.running().Share()
	mark := ""
	if err == nil {
		b, _ := json.Marshal(mine)
		sum := sha256.Sum256(b)
		mark = hex.EncodeToString(sum[:])
	}
	h.cloudMu.Lock()
	defer h.cloudMu.Unlock()
	now := time.Now()
	changed := err == nil && mark != h.cloudMark && now.After(h.cloudLast.Add(cloudSoon)) && h.cloudState.Error == ""
	if err == nil && !h.clouding && (now.After(h.cloudNext) || changed) {
		h.clouding, h.cloudLast = true, now
		go func() {
			names, shoots, err := h.cloudNow(mine)
			h.cloudMu.Lock()
			defer h.cloudMu.Unlock()
			h.clouding, h.cloudNext = false, time.Now().Add(cloudEvery)
			if h.cloudState.Error = ""; err != nil {
				h.cloudState.Error, h.cloudNext = cloudWords(err), time.Now().Add(cloudLater)
				return
			}
			h.cloudMark, h.cloudState.At, h.cloudState.Devices, h.cloudState.Shoots = mark, time.Now().UnixMilli(), names, shoots
			if shoots != nil && shoots.Sending != "" {
				h.cloudNext = time.Now().Add(cloudWhileSending) // the page says when it is all there
			}
			go h.tellPrompter(context.Background())
		}()
	}
	c := h.cloudState
	c.On = true
	return &c
}

// cloudNow puts what this machine knows in the cloud and joins what the other
// devices put there. It gives their names.
func (h *Hub) cloudNow(mine projects.Shared) ([]string, *CloudShoots, error) {
	device, err := h.cloudDevice()
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var got struct {
		Others []cloudOther `json:"others"`
		Shoots *CloudShoots `json:"shoots"`
	}
	send := map[string]any{"device": device, "name": h.Machine, "shared": mine}
	if err := h.appUpTo(ctx, cloudMost, "piprompter", "POST", "/cloud/orders", send, &got); err != nil {
		return nil, nil, err
	}
	if got.Shoots != nil {
		got.Shoots.Sending, got.Shoots.Problem = clean(got.Shoots.Sending), clean(got.Shoots.Problem)
	}
	names := []string{}
	for _, o := range got.Others {
		// One device's file that can't be joined (a newer Studio's, say) doesn't stop the others'
		if err := h.running().Meet(o.Shared); err == nil {
			names = append(names, clean(o.Name))
		}
	}
	return names, got.Shoots, nil
}

// cloudWords is why the cloud couldn't be used, as the Projects page says it.
func cloudWords(err error) string {
	s := err.Error()
	if _, after, ok := strings.Cut(s, " said: "); ok {
		return after
	}
	if strings.Contains(s, "isn't on this machine") {
		return "Keeping projects in the cloud needs the prompter, which isn't on this machine."
	}
	if strings.Contains(s, "isn't open") {
		return "Open the prompter: it carries your projects to the cloud."
	}
	if strings.Contains(s, "too old") {
		return "The prompter on this machine is too old to keep projects in the cloud. Update it."
	}
	return s
}

// setCloud turns keeping the projects in the cloud on or off.
func (h *Hub) setCloud(on bool) error {
	h.mu.Lock()
	next := h.settings
	next.Cloud = on
	h.mu.Unlock()
	if err := suite.WriteJSON(h.settingsPath(), next); err != nil {
		return problem(500, "The setting couldn't be saved. Is the disk full?")
	}
	h.mu.Lock()
	h.settings.Cloud = on
	h.mu.Unlock()
	h.cloudMu.Lock()
	h.cloudState, h.cloudNext, h.cloudMark = Cloud{}, time.Time{}, ""
	h.cloudMu.Unlock()
	return nil
}

// keepCloud looks at the cloud while Studio runs, whether or not anybody has
// the Projects page open: a change made from the prompter or by an AI goes up
// too, and what another device did is here before the page is opened.
func (h *Hub) keepCloud(stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case <-time.After(cloudSoon):
		}
		h.cloud() // does nothing when it is off, and no more often than it should
	}
}
