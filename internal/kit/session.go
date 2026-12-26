package kit

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os/exec"
	"slices"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// State is what a plug-in shows, for the try-out page.
type State struct {
	Status    string           `json:"status"` // starting, ready or failed
	Error     string           `json:"error,omitempty"`
	Note      string           `json:"note,omitempty"`
	Can       []string         `json:"can"`
	Controls  []map[string]any `json:"controls"`
	Values    map[string]any   `json:"values"`
	Axes      []map[string]any `json:"axes"` // of something that moves, and where it is on each
	At        map[string]any   `json:"at"`
	Recording bool             `json:"recording"`
	Battery   *int             `json:"battery,omitempty"`
}

// Session is one plug-in being tried in Studio. Nothing is connected: the code is told that it is the try-out, and anything it
// asks of a device is refused in the runner itself. Multicam runs the real ones.
type Session struct {
	mu      sync.Mutex
	state   State
	in      io.WriteCloser
	end     context.CancelFunc
	waiting map[int]chan string
	asked   int
	settled chan struct{}
	once    sync.Once
}

// Try starts a plug-in's code with this runner, and waits until it says that it is ready or what is wrong.
func Try(runner []string, code string) (*Session, error) {
	ctx, end := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, runner[0], runner[1:]...)
	cmd.Env = []string{} // it needs nothing from here
	suite.Quiet(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		end()
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		end()
		return nil, err
	}
	s := &Session{in: in, end: end, waiting: map[int]chan string{}, settled: make(chan struct{}),
		state: State{Status: "starting", Can: []string{}, Controls: []map[string]any{}, Values: map[string]any{}, Axes: []map[string]any{}, At: map[string]any{}}}
	go func() {
		s.listen(out)
		cmd.Wait()
		s.fail("It stopped.")
	}()
	s.send(map[string]any{"code": code})
	s.send(map[string]any{"do": "connect", "pretend": true, "options": map[string]any{}})
	select {
	case <-s.settled:
	case <-time.After(12 * time.Second):
		s.fail("It didn't get ready within 12 seconds")
	}
	if st := s.State(); st.Status == "failed" {
		s.Close()
		return nil, errors.New(st.Error)
	}
	return s, nil
}

func (s *Session) send(message any) error {
	line, err := json.Marshal(message)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err = s.in.Write(append(line, '\n'))
	return err
}

func (s *Session) fail(why string) {
	s.mu.Lock()
	if s.state.Status != "failed" {
		s.state.Status, s.state.Error = "failed", why
	}
	for id, w := range s.waiting {
		w <- s.state.Error
		delete(s.waiting, id)
	}
	s.mu.Unlock()
	s.once.Do(func() { close(s.settled) })
}

func (s *Session) listen(out io.Reader) {
	lines := bufio.NewScanner(out)
	lines.Buffer(make([]byte, 0, 64<<10), maxLine)
	for lines.Scan() {
		var m struct {
			Say      string
			ID       int
			Error    string
			Text     string
			On       bool
			Percent  int
			Can      []string
			Controls []map[string]any
			Values   map[string]any
			Axes     []map[string]any
			At       map[string]any
		}
		if json.Unmarshal(lines.Bytes(), &m) != nil {
			continue
		}
		if m.Say == "failed" || m.Say == "lost" {
			s.fail(m.Error)
			continue
		}
		s.mu.Lock()
		switch m.Say {
		case "can":
			s.state.Can = m.Can
		case "ready":
			if s.state.Status == "starting" {
				s.state.Status = "ready"
			}
			s.once.Do(func() { close(s.settled) })
		case "controls":
			s.state.Controls = m.Controls
			for _, c := range m.Controls {
				if v, set := c["value"]; set {
					s.state.Values[c["key"].(string)] = v
				}
			}
		case "values":
			maps.Copy(s.state.Values, m.Values)
		case "axes":
			s.state.Axes = m.Axes
		case "at":
			maps.Copy(s.state.At, m.At)
		case "note":
			s.state.Note = m.Text
		case "recording":
			s.state.Recording = m.On
		case "battery":
			s.state.Battery = &m.Percent
		case "done":
			if w := s.waiting[m.ID]; w != nil {
				w <- m.Error
				delete(s.waiting, m.ID)
			}
		}
		s.mu.Unlock()
	}
}

// State is a copy of how it is now.
func (s *Session) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.state
	st.Values, st.Controls, st.Can = maps.Clone(st.Values), slices.Clone(st.Controls), slices.Clone(st.Can)
	st.Axes, st.At = slices.Clone(st.Axes), maps.Clone(st.At)
	return st
}

// Do passes on what a person pressed: set, move, light, record or stop.
func (s *Session) Do(what string, more map[string]any) error {
	if !slices.Contains([]string{"set", "move", "light", "record", "stop"}, what) {
		return errors.New("there is no such thing to do")
	}
	w := make(chan string, 1)
	s.mu.Lock()
	if s.state.Status != "ready" {
		s.mu.Unlock()
		return errors.New("it isn't running")
	}
	s.asked++
	id := s.asked
	s.waiting[id] = w
	s.mu.Unlock()
	message := maps.Clone(more)
	if message == nil {
		message = map[string]any{}
	}
	message["do"], message["id"] = what, id
	if err := s.send(message); err != nil {
		return err
	}
	select {
	case why := <-w:
		if why != "" {
			return errors.New(why)
		}
		return nil
	case <-time.After(10 * time.Second):
		return errors.New("it didn't answer within 10 seconds")
	}
}

// Close ends the plug-in's program.
func (s *Session) Close() {
	s.mu.Lock()
	s.in.Close()
	s.mu.Unlock()
	time.AfterFunc(time.Second, s.end)
}
