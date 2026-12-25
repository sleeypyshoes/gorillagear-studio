package suite

import (
	"os"
	"path/filepath"
	"runtime"
)

// places is where each app's own installer puts it, so that one that hasn't
// been opened yet, and so has left no note, is found too.
func places(id string) []string {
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
		program := map[string]string{"piprompter": "PiPrompter", "multicam": "Multicam Viewer", "anysync": "AnySync"}[id]
		if program == "" {
			return nil
		}
		home, _ := os.UserHomeDir()
		inside := filepath.Join("Applications", program+".app", "Contents", "MacOS", program)
		return []string{filepath.Join("/", inside), filepath.Join(home, inside)}
	}
	return nil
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
