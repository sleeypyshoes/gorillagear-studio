// Package behave keeps how an AI is to behave in a chat: how much it says, whether it speaks while something is being
// recorded, and what else the person told it once and for all. behave.json has what counts everywhere. A project can have
// its own, which are kept with the project.
package behave

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

const (
	Brief   = "brief"   // does it, says that it's done, and what went wrong
	Chatty  = "chatty"  // says what it did and why, and what is next
	Silent  = "silent"  // not a word while something is being recorded
	Answers = "answers" // speaks then too, if it is spoken to

	MostWords = 2000
	fileName  = "behave.json"
)

var (
	ErrWords = errors.New("that is too long")
	ErrPick  = errors.New("that isn't one of the choices")
)

// Rules of a project may be empty, in part or all of them: then the usual ones count.
type Rules struct {
	Talk  string `json:"talk,omitempty"`
	Take  string `json:"take,omitempty"`
	Words string `json:"words,omitempty"` // the person's own instructions
}

var Usual = Rules{Talk: Brief, Take: Silent}

// Clean checks rules that came from elsewhere, and leaves out what can't be seen in their words.
func (r Rules) Clean() (Rules, error) {
	if r.Talk != "" && r.Talk != Brief && r.Talk != Chatty || r.Take != "" && r.Take != Silent && r.Take != Answers {
		return r, ErrPick
	}
	r.Words = strings.TrimSpace(strings.Map(func(c rune) rune {
		if c == '\t' {
			return ' '
		}
		if c < ' ' && c != '\n' || c >= 0x7f && c < 0xa0 || c >= 0x200b && c <= 0x200f || c >= 0x202a && c <= 0x202e || c >= 0x2066 && c <= 0x2069 {
			return -1
		}
		return c
	}, strings.ToValidUTF8(r.Words, "")))
	if utf8.RuneCountInString(r.Words) > MostWords {
		return r, ErrWords
	}
	return r, nil
}

// Over is how it is with these rules of a project over the usual ones. The words of both count, so they aren't put together here.
func (r Rules) Over(usual Rules) Rules {
	if r.Talk == "" {
		r.Talk = usual.Talk
	}
	if r.Take == "" {
		r.Take = usual.Take
	}
	return r
}

type Store struct{ Dir string }

func (s Store) path() string { return filepath.Join(s.Dir, fileName) }

// Read gives the usual rules, and whether anybody has ever set them here.
func (s Store) Read() (Rules, bool, error) {
	var r Rules
	err := suite.ReadShared(s.path(), &r)
	if errors.Is(err, fs.ErrNotExist) {
		return Usual, false, nil
	}
	if err == nil {
		r, err = r.Clean()
	}
	if err != nil {
		return Usual, false, errors.New(fileName + " can't be read")
	}
	return r.Over(Usual), true, nil
}

func (s Store) Change(do func(*Rules)) (now Rules, err error) {
	err = suite.ChangeShared(s.path(), func(f map[string]json.RawMessage) error {
		all, _ := json.Marshal(f)
		if json.Unmarshal(all, &now) != nil {
			return errors.New(fileName + " is damaged")
		}
		now = now.Over(Usual)
		do(&now)
		if now, err = now.Clean(); err != nil {
			return err
		}
		now = now.Over(Usual)
		for name, v := range map[string]string{"talk": now.Talk, "take": now.Take, "words": now.Words} {
			f[name], _ = json.Marshal(v)
		}
		return nil
	})
	return now, err
}

// Forget goes back to how it comes.
func (s Store) Forget() error {
	if err := os.Remove(s.path()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
