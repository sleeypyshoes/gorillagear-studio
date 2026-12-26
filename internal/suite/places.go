package suite

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// places is where each app's own installer puts it, so that one that hasn't
// been opened yet, and so has left no note, is found too.
func places(id string) []string {
	return append(besideParts(id), ownPlaces(id)...)
}

func ownPlaces(id string) []string {
	switch runtime.GOOS {
	case "windows":
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			return nil
		}
		programs := filepath.Join(base, "Programs")
		switch id {
		case "piprompter":
			return []string{filepath.Join(programs, "PiPrompter", "PiPrompter.exe")}
		case "multicam":
			return []string{filepath.Join(programs, "Multicam Viewer", "Multicam Viewer.exe")}
		case "anysync":
			return []string{filepath.Join(programs, "anysync", "AnySync.exe"), filepath.Join(programs, "AnySync", "AnySync.exe")}
		}
	case "darwin":
		program := programs[id]
		if program == "" {
			return nil
		}
		home, _ := os.UserHomeDir()
		inside := filepath.Join("Applications", program+".app", "Contents", "MacOS", program)
		return []string{filepath.Join("/", inside), filepath.Join(home, inside)}
	}
	return nil
}

var programs = map[string]string{"piprompter": "PiPrompter", "multicam": "Multicam Viewer", "anysync": "AnySync"}

// PartsFolders are where the parts that came with Studio are, or only what they say about themselves (<id>.json).
// Replaced in tests.
var PartsFolders = func() []string {
	var found []string
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		found = append(found, filepath.Join(filepath.Dir(exe), "Parts"))
	}
	if at := os.Getenv("GORILLAGEAR_PARTS"); at != "" { // the phone app says where
		found = append(found, at)
	}
	if runtime.GOOS == "darwin" {
		found = append(found, "/Library/Application Support/GORILLAGEAR Studio/Parts")
	}
	return found
}

func besideParts(id string) []string {
	program := programs[id]
	if program == "" {
		return nil
	}
	var found []string
	for _, folder := range PartsFolders() {
		switch runtime.GOOS {
		case "windows":
			found = append(found, filepath.Join(folder, program, program+".exe"))
		case "linux":
			found = append(found, filepath.Join(folder, id, id)) // AnySync; the other two are services on a Pi
		case "darwin":
			found = append(found, filepath.Join(folder, program+".app", "Contents", "MacOS", program))
		}
	}
	return found
}

// heldPart is what a part that came with Studio says about itself. Its own note comes with its first start, and an older one of
// that may still be there.
func heldPart(id string) (Manifest, bool) {
	for _, folder := range PartsFolders() {
		var m Manifest
		if readFile(filepath.Join(folder, id+".json"), &m) == nil && m.ID == id {
			return m, true
		}
	}
	return Manifest{}, false
}

// HeldVersion is the version of a part that came with Studio.
func HeldVersion(id string) string {
	m, _ := heldPart(id)
	return m.Version
}

// Held are the parts that came with Studio, which it updates together.
func Held() []string {
	found := []string{}
	for _, k := range catalogue {
		if _, ok := heldPart(k.id); ok {
			found = append(found, k.id)
		}
	}
	return found
}

// Newer says whether version a comes after b. Anything that isn't numbers and dots counts as oldest.
func Newer(a, b string) bool {
	x, y := numbers(a), numbers(b)
	for i := range max(len(x), len(y)) {
		var p, q int
		if i < len(x) {
			p = x[i]
		}
		if i < len(y) {
			q = y[i]
		}
		if p != q {
			return p > q
		}
	}
	return false
}

func numbers(version string) []int {
	var found []int
	for _, part := range strings.Split(version, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil
		}
		found = append(found, n)
	}
	return found
}

// atItsPlace is an entry for an app found that way. Its version and what else
// it says about itself come with its first start.
func atItsPlace(k known, places []string) (Entry, bool) {
	for _, p := range places {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			m := Manifest{ID: k.id, Name: k.name, Kind: "app", RunsOn: k.runsOn}
			if k.port > 0 {
				m.Serves = &Serves{Port: k.port, Page: "/"}
			}
			return Entry{Manifest: m, Launch: []string{p}}, true
		}
	}
	return Entry{}, false
}
