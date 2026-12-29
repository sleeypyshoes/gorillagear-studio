// Package ai keeps the AIs a person has added, which every app shares, and
// asks one of them for something. The suite never supplies an AI or needs one.
package ai

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

const (
	Claude     = "anthropic"
	Gemini     = "gemini"
	Compatible = "openai-compatible" // many companies, and most programs that run a model locally

	settingsFile = "ai.json"
	keysFile     = "ai-keys.json"
)

// Provider is one AI, without its key.
type Provider struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Name string `json:"name"`
	URL  string `json:"url,omitempty"` // only for openai-compatible
	Fast string `json:"fast"`
	Best string `json:"best"`
}

// Settings are ai.json. Whether a feature is on at all is in switches.json.
type Settings struct {
	Default   string             `json:"default"`
	Providers []Provider         `json:"providers"`
	Features  map[string]string  `json:"features"` // provider ids, only where they differ from the default
	Services  map[string]Service `json:"services"`
}

// Service holds a sound service's choices.
type Service struct {
	Region string `json:"region,omitempty"`
}

// Regions are the choices for a service that keeps its customers' data in one
// place or another. The key only works in the right one.
var Regions = map[string][]string{"assemblyai": {"us", "eu"}}

// Sound services do a job an AI can't take over here. Their keys are kept in
// the same place, and the default AI doesn't affect them.
var Sound = map[string]string{"assemblyai": "AssemblyAI", "auphonic": "Auphonic"}

// Store is the shared Studio folder.
type Store struct{ Dir string }

func load(path string, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return suite.ReadJSON(f, v)
}

// Settings gives what has been set up. Nothing yet is not an error.
func (s Store) Settings() (Settings, error) {
	var f struct {
		Settings
		Version int `json:"version"`
	}
	if err := load(filepath.Join(s.Dir, settingsFile), &f); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Settings{}, errors.New(settingsFile + " " + err.Error())
	}
	if f.Version > 1 {
		return Settings{}, errors.New(settingsFile + " was made by a newer version. Update the hub")
	}
	return f.Settings, nil
}

func (s Store) keys() (map[string]string, error) {
	var f struct {
		Version int               `json:"version"`
		Keys    map[string]string `json:"keys"`
	}
	if err := load(filepath.Join(s.Dir, keysFile), &f); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New(keysFile + " " + err.Error())
	}
	if f.Version > 1 {
		return nil, errors.New(keysFile + " was made by a newer version. Update the hub")
	}
	return f.Keys, nil
}

// Key is for asking the provider, and goes nowhere else. A local model often
// has none.
func (s Store) Key(id string) (string, error) {
	keys, err := s.keys()
	return keys[id], err
}

// HasKey says whether there is a key, and never what it is.
func (s Store) HasKey(id string) bool {
	key, err := s.Key(id)
	return err == nil && key != ""
}

// Kept lists what there are keys for.
func (s Store) Kept() ([]string, error) {
	keys, err := s.keys()
	return slices.Sorted(maps.Keys(keys)), err
}

// SetKey saves a key, or removes it if it is "".
func (s Store) SetKey(id, key string) error {
	return s.change(keysFile, "keys", func(keys map[string]json.RawMessage) (err error) {
		if delete(keys, id); key != "" {
			keys[id], err = json.Marshal(key)
		}
		return err
	})
}

// change edits one object in a shared file and keeps what it doesn't know.
func (s Store) change(file, part string, do func(map[string]json.RawMessage) error) error {
	return suite.ChangeShared(filepath.Join(s.Dir, file), func(f map[string]json.RawMessage) (err error) {
		in := map[string]json.RawMessage{}
		if raw, ok := f[part]; ok && json.Unmarshal(raw, &in) != nil {
			return errors.New(file + " can't be read, so it wasn't changed")
		}
		if in == nil {
			in = map[string]json.RawMessage{}
		}
		if err := do(in); err != nil {
			return err
		}
		f[part], err = json.Marshal(in)
		return err
	})
}

// changeProviders edits the list, one provider being one set of fields, so
// that anything another app adds to one is kept.
func (s Store) changeProviders(do func([]map[string]json.RawMessage) []map[string]json.RawMessage) error {
	return suite.ChangeShared(filepath.Join(s.Dir, settingsFile), func(f map[string]json.RawMessage) (err error) {
		list := []map[string]json.RawMessage{}
		if raw, ok := f["providers"]; ok && json.Unmarshal(raw, &list) != nil {
			return errors.New(settingsFile + " can't be read, so it wasn't changed")
		}
		if list = do(list); list == nil {
			list = []map[string]json.RawMessage{}
		}
		if f["providers"], err = json.Marshal(list); err != nil {
			return err
		}
		if _, ok := f["default"]; !ok {
			f["default"] = json.RawMessage(`""`)
		}
		return nil
	})
}

func idOf(p map[string]json.RawMessage) (id string) {
	json.Unmarshal(p["id"], &id)
	return id
}

// Save adds a provider, or changes the one with the same id. The key goes
// first, so a provider is never listed without the key it needs. A key of ""
// leaves the old one.
func (s Store) Save(p Provider, key string) error {
	if key != "" {
		if err := s.SetKey(p.ID, key); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return s.changeProviders(func(list []map[string]json.RawMessage) []map[string]json.RawMessage {
		i := slices.IndexFunc(list, func(x map[string]json.RawMessage) bool { return idOf(x) == p.ID })
		if i < 0 {
			i, list = len(list), append(list, map[string]json.RawMessage{})
		}
		json.Unmarshal(raw, &list[i]) // adds to what is there
		return list
	})
}

// Remove takes a provider and its key away. A feature that was given this one
// keeps the choice, so it does without rather than moving to another by itself.
func (s Store) Remove(id string) error {
	if err := s.SetKey(id, ""); err != nil {
		return err
	}
	now, err := s.Settings()
	if err != nil {
		return err
	}
	if now.Default == id {
		if err := s.SetDefault(""); err != nil {
			return err
		}
	}
	return s.changeProviders(func(list []map[string]json.RawMessage) []map[string]json.RawMessage {
		return slices.DeleteFunc(list, func(p map[string]json.RawMessage) bool { return idOf(p) == id })
	})
}

// SetDefault picks the AI for everything without a choice of its own.
func (s Store) SetDefault(id string) error {
	return suite.ChangeShared(filepath.Join(s.Dir, settingsFile), func(f map[string]json.RawMessage) (err error) {
		f["default"], err = json.Marshal(id)
		return err
	})
}

// SetRegion saves where a sound service's account is.
func (s Store) SetRegion(service, region string) error {
	return s.change(settingsFile, "services", func(in map[string]json.RawMessage) (err error) {
		one := map[string]json.RawMessage{}
		if raw, ok := in[service]; ok && json.Unmarshal(raw, &one) != nil || one == nil {
			one = map[string]json.RawMessage{}
		}
		if region != "" {
			if one["region"], err = json.Marshal(region); err != nil {
				return err
			}
		}
		in[service], err = json.Marshal(one)
		return err
	})
}

// SetFeature picks a provider for one feature. With "", it uses the default.
func (s Store) SetFeature(feature, to string) error {
	return s.change(settingsFile, "features", func(in map[string]json.RawMessage) (err error) {
		if delete(in, feature); to != "" {
			in[feature], err = json.Marshal(to)
		}
		return err
	})
}

// For gives the provider a feature uses, if any.
func (s Settings) For(feature string) (Provider, bool) {
	to, chosen := s.Features[feature]
	if !chosen {
		to = s.Default
	}
	return s.Find(to)
}

func (s Settings) Find(id string) (Provider, bool) {
	i := slices.IndexFunc(s.Providers, func(p Provider) bool { return p.ID == id && id != "" })
	if i < 0 {
		return Provider{}, false
	}
	return s.Providers[i], true
}

var notID = regexp.MustCompile(`[^a-z0-9]+`)

// NewID makes an id from a name, away from the ones that mean something else.
func NewID(name string) string {
	id := cmp.Or(strings.Trim(notID.ReplaceAllString(strings.ToLower(name), "-"), "-"), "ai")
	if len(id) > 40 {
		id = strings.Trim(id[:40], "-")
	}
	if _, sound := Sound[id]; sound {
		id += "-ai"
	}
	return id
}

// CleanURL tidies an address someone typed. Off this network it must be https,
// because the key and the script would otherwise cross the internet in the open.
func CleanURL(text string) (string, error) {
	text = strings.TrimSpace(text)
	if !strings.Contains(text, "://") {
		text = "http://" + text
	}
	u, err := url.Parse(text)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("that address doesn't look right. It should be like http://127.0.0.1:11434/v1")
	}
	if u.Scheme == "http" && !nearby(u.Hostname()) {
		return "", errors.New("an address on the internet has to start with https://")
	}
	if u.Path = strings.TrimRight(u.Path, "/"); u.Path == "" {
		u.Path = "/v1"
	}
	return u.String(), nil
}

func nearby(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	host = strings.ToLower(host)
	return host == "localhost" || strings.HasSuffix(host, ".local")
}
