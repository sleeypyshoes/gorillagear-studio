// Package connect keeps connector.json: which AIs may use the suite, and
// whether they may at all. Only sums of their keys are kept.
package connect

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// What a connection may do.
const (
	Look   = "look"   // see everything it is shown, change nothing
	Do     = "do"     // also do things, with the person's yes for some
	Record = "record" // the same, and start and stop recording without asking. From before All, for those who chose it
	All    = "all"    // do what the person asks it to: their asking is the yes
)

// Known says whether that is something a connection may be set to.
func Known(can string) bool { return can == Look || can == Do || can == Record || can == All }

// Does says whether it may do things at all.
func (a AI) Does() bool { return a.Can == Do || a.Can == Record || a.Can == All }

const (
	keyStart  = "ggs_"
	seenEvery = time.Minute
	most      = 20
)

type AI struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Can   string `json:"can"`
	Added int64  `json:"added"`
	Seen  int64  `json:"seen"`
	Sum   string `json:"key_sha256"`
	// Sign-ins made with the key by an AI that comes in from the internet.
	Grants []Grant `json:"sign_ins,omitempty"`
}

// Settings is the file. With none, everything is off.
type Settings struct {
	On   bool `json:"on"`
	Away bool `json:"away"` // the door for a secure address from the internet
	Sees bool `json:"sees"` // they may have pictures from the cameras. Off until the person says so
	AIs  []AI `json:"ais"`
}

var (
	ErrGone = errors.New("that connection isn't on this machine any more")
	ErrMost = errors.New("that's a lot of connections. Remove one first")
)

type Store struct{ Dir string }

func (s Store) path() string { return filepath.Join(s.Dir, "connector.json") }

// Settings reads the file. One that can't be read lets nobody in, but it is tried again first: on Windows a file that is
// just being saved, or looked at by a virus checker, can be refused for a moment.
func (s Store) Settings() (Settings, error) {
	for try := 1; ; try++ {
		now, err := s.settings()
		if err == nil || try == 4 {
			return now, err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (s Store) settings() (Settings, error) {
	var now Settings
	f, err := os.Open(s.path())
	if errors.Is(err, fs.ErrNotExist) {
		return Settings{}, nil
	}
	if err != nil {
		return Settings{}, err
	}
	defer f.Close()
	if err := suite.ReadJSON(f, &now); err != nil {
		return Settings{}, errors.New("connector.json " + err.Error())
	}
	return now, nil
}

func (s Store) change(do func(*Settings) error) error {
	return suite.ChangeShared(s.path(), func(f map[string]json.RawMessage) error {
		var now Settings
		all, _ := json.Marshal(f)
		if json.Unmarshal(all, &now) != nil {
			return errors.New("connector.json is damaged")
		}
		if err := do(&now); err != nil {
			return err
		}
		if now.AIs == nil {
			now.AIs = []AI{}
		}
		for name, v := range map[string]any{"on": now.On, "away": now.Away, "sees": now.Sees, "ais": now.AIs} {
			data, err := json.Marshal(v)
			if err != nil {
				return err
			}
			f[name] = data
		}
		return nil
	})
}

func sum(key string) string {
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:])
}

// Add lets an AI in and returns its key, which is never shown again. The first
// one turns the connector on.
func (s Store) Add(name, can string) (AI, string, error) {
	now := time.Now().UnixMilli()
	key := keyStart + strings.ToLower(rand.Text())
	a := AI{ID: strings.ToLower(rand.Text()[:8]), Name: name, Can: can, Added: now, Sum: sum(key)}
	err := s.change(func(st *Settings) error {
		if len(st.AIs) >= most {
			return ErrMost
		}
		if len(st.AIs) == 0 {
			st.On = true
		}
		st.AIs = append(st.AIs, a)
		return nil
	})
	return a, key, err
}

func (s Store) Remove(id string) error {
	return s.change(func(st *Settings) error {
		had := len(st.AIs)
		if st.AIs = slices.DeleteFunc(st.AIs, func(a AI) bool { return a.ID == id }); len(st.AIs) == had {
			return ErrGone
		}
		return nil
	})
}

func (s Store) SetOn(on bool) error {
	return s.change(func(st *Settings) error { st.On = on; return nil })
}

func (s Store) SetAway(on bool) error {
	return s.change(func(st *Settings) error { st.Away = on; return nil })
}

func (s Store) SetSees(on bool) error {
	return s.change(func(st *Settings) error { st.Sees = on; return nil })
}

// SetCan changes what a connection may do.
func (s Store) SetCan(id, can string) error {
	return s.change(func(st *Settings) error {
		for i := range st.AIs {
			if st.AIs[i].ID == id {
				st.AIs[i].Can = can
				return nil
			}
		}
		return ErrGone
	})
}

// Who finds the connection a key belongs to, and notes that it was used.
func (s Store) Who(key string) (AI, bool) {
	now, err := s.Settings()
	if err != nil || !now.On || !strings.HasPrefix(key, keyStart) {
		return AI{}, false
	}
	want := []byte(sum(key))
	for _, a := range now.AIs {
		if subtle.ConstantTimeCompare([]byte(a.Sum), want) != 1 {
			continue
		}
		s.seen(a)
		return a, true
	}
	return AI{}, false
}

// seen notes that a connection was used. Not being able to is no reason to refuse.
func (s Store) seen(a AI) {
	t := time.Now()
	if t.Sub(time.UnixMilli(a.Seen)) <= seenEvery {
		return
	}
	s.change(func(st *Settings) error {
		for i := range st.AIs {
			if st.AIs[i].ID == a.ID {
				st.AIs[i].Seen = t.UnixMilli()
			}
		}
		return nil
	})
}

// Still says whether a connection is there, switched on and may do things.
func (s Store) Still(id string) bool {
	now, err := s.Settings()
	return err == nil && now.On && slices.ContainsFunc(now.AIs, func(a AI) bool { return a.ID == id && a.Does() })
}
