package shoots

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Hearing finds out what is said in files that no prompter took notes of, with
// PiPrompter's speech recogniser on this machine. What it hears is kept, by
// file, so nothing is listened to twice. One file at a time.
type Hearing struct {
	Dir string // the shared Studio folder

	mu   sync.Mutex
	now  *listening
	last map[string]string // what went wrong with a file, the last time
}

type listening struct {
	media      string
	at, length float64
	engine     string
	done       chan struct{}
	stop       context.CancelFunc
}

// heard is one file's words, as they are kept: a list for each stretch of speech.
type heard struct {
	Media  string    `json:"media"`            // for a person who looks in the folder
	Engine string    `json:"engine,omitempty"` // what listened, so AnySync knows whether a better one could do more
	Words  [][][]any `json:"words"`
}

var ErrHearing = errors.New("it is still listening to another file")

// kept is where the words of a file are. Its name, size and time say which file
// it is, so it may be moved. AnySync finds them the same way (src/engine/heard.js
// there), so what one has listened to the other needn't.
func (h *Hearing) kept(media string) (string, error) {
	info, err := os.Stat(media)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("the file isn't there")
	}
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\n%d\n%d", filepath.Base(media), info.Size(), info.ModTime().UnixNano()))
	return filepath.Join(h.Dir, "heard", fmt.Sprintf("%x.json", sum[:16])), nil
}

// Heard is what was heard in a file, and whether it was ever listened to.
func (h *Hearing) Heard(media string) ([]Line, bool) {
	path, err := h.kept(media)
	if err != nil {
		return nil, false
	}
	var was heard
	if data := contents(path); data == nil || json.Unmarshal(data, &was) != nil {
		return nil, false
	}
	out := []Line{}
	for _, stretch := range was.Words {
		words := []Word{}
		for _, w := range stretch {
			if len(w) < 3 {
				continue
			}
			text, ok := w[0].(string)
			from, ok2 := w[1].(float64)
			to, ok3 := w[2].(float64)
			if text = strings.TrimSpace(text); ok && ok2 && ok3 && text != "" {
				words = append(words, Word{text, from, max(from, to)})
			}
		}
		if len(words) > 0 {
			out = append(out, Line{Heard: true}.of(words))
		}
	}
	return out, true
}

// Now is the file being listened to, if there is one, and how far that is from 0 to 1.
func (h *Hearing) Now() (media string, part float64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.now == nil {
		return "", 0
	}
	if h.now.length > 0 {
		part = min(1, h.now.at/h.now.length)
	}
	return h.now.media, part
}

// Wrong is what went wrong with a file, once: it may be tried again after that.
func (h *Hearing) Wrong(media string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	said := h.last[media]
	delete(h.last, media)
	return said
}

// Listen begins on a file and doesn't wait for it: the channel closes at the
// end. program is what to start, to which the file is added.
func (h *Hearing) Listen(program []string, media string) (<-chan struct{}, error) {
	path, err := h.kept(media)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.now != nil {
		if h.now.media == media {
			return h.now.done, nil
		}
		return nil, ErrHearing
	}
	ctx, stop := context.WithCancel(context.Background())
	now := &listening{media: media, done: make(chan struct{}), stop: stop}
	h.now = now
	go func() {
		defer stop()
		words, err := h.run(ctx, now, append(program[:len(program):len(program)], media))
		if err == nil {
			err = suite.WriteJSON(path, heard{media, now.engine, words})
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.last == nil {
			h.last = map[string]string{}
		}
		if delete(h.last, media); err != nil {
			h.last[media] = err.Error()
		}
		h.now = nil
		close(now.done)
	}()
	return now.done, nil
}

func (h *Hearing) run(ctx context.Context, now *listening, program []string) ([][][]any, error) {
	cmd := exec.CommandContext(ctx, program[0], program[1:]...)
	suite.Quiet(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, errors.New("PiPrompter couldn't be started")
	}
	defer func() {
		cmd.Process.Kill()
		cmd.Wait()
	}()
	words := [][][]any{}
	lines := bufio.NewScanner(out)
	lines.Buffer(nil, mostWords)
	for lines.Scan() {
		var said struct {
			Seconds float64 `json:"seconds"`
			Engine  string  `json:"engine"`
			At      float64 `json:"at"`
			Words   [][]any `json:"words"`
			Done    bool    `json:"done"`
			Error   string  `json:"error"`
		}
		if json.Unmarshal(lines.Bytes(), &said) != nil {
			continue
		}
		switch {
		case said.Error != "":
			return nil, errors.New(said.Error)
		case said.Done:
			return words, nil
		case len(said.Words) > 0:
			words = append(words, said.Words)
		}
		if said.Engine != "" {
			now.engine = said.Engine
		}
		h.mu.Lock()
		now.at, now.length = max(now.at, said.At), max(now.length, said.Seconds)
		h.mu.Unlock()
	}
	return nil, errors.New("PiPrompter stopped before the end")
}

// Close stops listening.
func (h *Hearing) Close() {
	h.mu.Lock()
	now := h.now
	h.mu.Unlock()
	if now != nil {
		now.stop()
		<-now.done
	}
}
