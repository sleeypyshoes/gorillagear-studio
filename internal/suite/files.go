package suite

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

const maxJSON = 4 << 20

var validID = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,99}$`)

// ReadJSON reads a JSON file. Its errors never include the file's contents,
// because some files in a shoot hold the script.
func ReadJSON(f io.Reader, v any) error {
	data, err := io.ReadAll(io.LimitReader(f, maxJSON+1))
	if err != nil {
		return errors.New("could not be read")
	}
	if len(data) > maxJSON {
		return errors.New("is too large")
	}
	if json.Unmarshal(data, v) != nil {
		return errors.New("is damaged")
	}
	return nil
}

func readFile(path string, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return ReadJSON(f, v)
}

// WriteJSON saves in one step, so a crash can't leave half a file.
func WriteJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return WriteFile(path, append(data, '\n'))
}

// WriteFile does the same for a file of any kind.
func WriteFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Manifest is suite-app.json. Fields the hub doesn't use are left out, so a
// newer app can't break it by changing one.
type Manifest struct {
	Suite   int      `json:"suite"`
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	By      string   `json:"by,omitempty"`
	Version string   `json:"version"`
	API     int      `json:"api"`
	Repo    string   `json:"repo,omitempty"`
	RunsOn  []string `json:"runs_on,omitempty"`
	Window  *Window  `json:"window,omitempty"`
	Serves  *Serves  `json:"serves,omitempty"`
	Updates string   `json:"updates,omitempty"`
	Holds   []string `json:"holds,omitempty"` // the hub: the parts that came with it, which it updates

	Provides Provides `json:"provides,omitempty"`

	Features []Feature `json:"features,omitempty"`
}

// Provides is what an app does for the others, by name.
type Provides map[string]json.RawMessage

// UnmarshalJSON takes a shape the hub doesn't know for nothing at all.
func (p *Provides) UnmarshalJSON(data []byte) error {
	var got map[string]json.RawMessage
	if json.Unmarshal(data, &got) == nil {
		*p = got
	}
	return nil
}

// Feature is a built-in part of an app that can be switched off.
type Feature struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Default bool   `json:"default"`
	// For a feature that uses the person's AI: "fast" or "best", and what it sends.
	AI    string `json:"ai,omitempty"`
	Sends string `json:"sends,omitempty"`
	// Other services it can't work without, such as "assemblyai".
	Needs []string `json:"needs,omitempty"`
}

type Window struct {
	None       bool `json:"none,omitempty"` // it takes --no-window, and its page knows how to sit inside the hub's
	Desktop    bool `json:"desktop"`
	Fullscreen bool `json:"fullscreen"`
}

type Serves struct {
	Port int    `json:"port"`
	Page string `json:"page"`
}

// Entry is apps/<id>.json: the manifest, plus how to start the app.
type Entry struct {
	Manifest
	InstalledAt string   `json:"installed_at,omitempty"`
	Launch      []string `json:"launch"`
	// The hub: the program and arguments that run one kit plug-in, closed off (internal/kit). Multicam starts it.
	KitRunner []string `json:"kit_runner,omitempty"`
}

// Running is running/<id>.json.
type Running struct {
	Port int `json:"port,omitempty"`
	PID  int `json:"pid"`
}

// Installed lists the apps that left a note in the shared folder and whose
// program is still there. An empty launch list means a service.
func Installed(dir string) []Entry {
	paths, _ := filepath.Glob(filepath.Join(dir, "apps", "*.json"))
	var found []Entry
	for _, p := range paths {
		var e Entry
		if readFile(p, &e) != nil || !validID.MatchString(e.ID) || e.ID+".json" != filepath.Base(p) {
			continue
		}
		if len(e.Launch) > 0 {
			if !filepath.IsAbs(e.Launch[0]) || !ownFile(p) || !ownFile(filepath.Dir(p)) {
				continue // the hub starts what the note says, so the note has to be the person's own
			}
			if info, err := os.Stat(e.Launch[0]); err != nil || info.IsDir() {
				continue
			}
		}
		found = append(found, e)
	}
	return found
}

func readRunning(dir, id string) (Running, bool) {
	var r Running
	err := readFile(filepath.Join(dir, "running", id+".json"), &r)
	return r, err == nil && r.Port >= 0 && r.Port < 65536
}

// Register writes the two small files for an installed app and returns a
// function that removes the running one.
func Register(dir string, e Entry, r Running) (func(), error) {
	if !validID.MatchString(e.ID) {
		return nil, fmt.Errorf("%q is not a valid id", e.ID)
	}
	note := filepath.Join(dir, "apps", e.ID+".json")
	var old Entry
	if readFile(note, &old) == nil && old.InstalledAt != "" {
		e.InstalledAt = old.InstalledAt
	}
	if err := WriteJSON(note, e); err != nil {
		return nil, err
	}
	run := filepath.Join(dir, "running", e.ID+".json")
	if err := WriteJSON(run, r); err != nil {
		return nil, err
	}
	return func() { os.Remove(run) }, nil
}

// PINRequired reads the shared switch. A damaged file means the PIN is needed.
// A missing one means nobody has chosen, which is reported separately.
func PINRequired(dir string) (required, chosen bool) {
	var s struct {
		Version int   `json:"version"`
		PIN     *bool `json:"pin_required"`
	}
	err := readFile(filepath.Join(dir, switchName), &s)
	if errors.Is(err, os.ErrNotExist) {
		return false, false
	}
	if err != nil || s.PIN == nil || s.Version > 1 {
		return true, true
	}
	return *s.PIN, true
}

// RunningPort is the port an app says it is on. Ping it before trusting it.
func RunningPort(dir, id string) int {
	r, _ := readRunning(dir, id)
	return r.Port
}
