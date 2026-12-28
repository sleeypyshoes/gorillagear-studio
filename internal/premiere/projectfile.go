package premiere

import (
	"bytes"
	"compress/gzip"
	"context"
	"embed"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// New project files, and opening them. The blanks are AnySync's own (its
// src/engine/projectfiles.js writes them the same way): Premiere has no way to
// make one without being open.

//go:embed blank-premiere-*.prproj.xml
var blanks embed.FS

// The blanks there are, oldest first. A newer Premiere asks to convert an older project and saves a copy of it; an older one
// can't open a newer project at all.
var blankYears = []int{2026, 2027}

var (
	appName  = regexp.MustCompile(`(?i)^Adobe Premiere\b.*\b(20\d\d)$`)
	appFile  = regexp.MustCompile(`(?i)premiere.*\.(exe|app)$`)
	leftName = regexp.MustCompile(`^(\d\d)\.\d+$`)
)

// year is the newest Premiere on this machine, or 0.
func year() int {
	apps, kept := []string{}, []string{}
	switch runtime.GOOS {
	case "windows":
		for _, d := range []string{os.Getenv("ProgramW6432"), os.Getenv("ProgramFiles"), `C:\Program Files`} {
			if d != "" {
				apps = append(apps, filepath.Join(d, "Adobe"))
			}
		}
		if d := os.Getenv("APPDATA"); d != "" {
			kept = append(kept, filepath.Join(d, "Adobe", "Premiere Pro"))
		}
	case "darwin":
		apps = append(apps, "/Applications")
		if home, err := os.UserHomeDir(); err == nil {
			kept = append(kept, filepath.Join(home, "Library", "Application Support", "Adobe", "Premiere Pro"))
		}
	}
	return yearIn(apps, kept)
}

// yearIn looks at what is installed, and only then at what settings have been left.
func yearIn(apps, kept []string) int {
	newest := 0
	for _, dir := range apps {
		list, _ := os.ReadDir(dir)
		for _, d := range list {
			m := appName.FindStringSubmatch(d.Name())
			if m == nil || strings.Contains(strings.ToLower(d.Name()), "elements") {
				continue
			}
			inside, _ := os.ReadDir(filepath.Join(dir, d.Name())) // removing Premiere can leave its folder behind
			for _, f := range inside {
				if appFile.MatchString(f.Name()) {
					n, _ := strconv.Atoi(m[1])
					newest = max(newest, n)
				}
			}
		}
	}
	if newest > 0 {
		return newest
	}
	for _, dir := range kept {
		list, _ := os.ReadDir(dir)
		for _, d := range list {
			if m := leftName.FindStringSubmatch(d.Name()); m != nil {
				n, _ := strconv.Atoi(m[1])
				newest = max(newest, 2000+n)
			}
		}
	}
	return newest
}

// blankFor is the newest blank that Premiere can open without converting it.
func blankFor(year int) int {
	best := blankYears[0]
	for _, y := range blankYears {
		if y <= year {
			best = y
		}
	}
	return best
}

// NewProject writes an empty project, for the Premiere on this machine or else the one the person said they use (0 if they
// haven't). It never writes over a file: then the error is fs.ErrExist.
func NewProject(path string, said int) error {
	y := year()
	if y == 0 {
		y = said
	}
	return newProject(path, blankFor(y))
}

func newProject(path string, year int) error {
	raw, err := blanks.ReadFile(fmt.Sprintf("blank-premiere-%d.prproj.xml", year))
	if err != nil {
		return err
	}
	full, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	said := full
	if runtime.GOOS == "windows" {
		said = `\\?\` + full
	}
	put := func(from, to string) {
		var safe bytes.Buffer
		xml.EscapeText(&safe, []byte(to))
		raw = bytes.Replace(raw, []byte(from), safe.Bytes(), 1)
	}
	put("{{PROJECT_PATH}}", said)
	put("{{PARENT_PATH}}", filepath.Dir(filepath.Dir(full)))
	var zipped bytes.Buffer
	z := gzip.NewWriter(&zipped)
	z.Write(raw)
	if err := z.Close(); err != nil {
		return err
	}
	f, err := os.OpenFile(full, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(zipped.Bytes())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(full) // half a project is worse than none
	}
	return err
}

// SamePath says whether two paths are one file. Premiere has its own ways to write them.
func SamePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	plain := func(s string) string {
		s = strings.TrimPrefix(s, `\\?\`)
		if runtime.GOOS == "windows" {
			s = strings.ReplaceAll(s, "/", `\`)
		}
		return filepath.Clean(s)
	}
	if a, b = plain(a), plain(b); a == b {
		return true
	}
	one, err := os.Stat(a)
	two, err2 := os.Stat(b)
	return err == nil && err2 == nil && os.SameFile(one, two)
}

// ---- Opening one

const heardIn = 5 * time.Second // the panel says so every second

// bridge is the folder that requests go through (premiere-panel/panel.js works it out the same way).
func bridge() (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".gorillagear-premiere"), err
}

// Running says whether Premiere is open with Studio's panel in it, without asking it anything.
func (p *Program) Running() bool { return Heard() }

// Heard is the same, for when there is no Program at hand.
func Heard() bool {
	dir, err := bridge()
	if err != nil {
		return false
	}
	at, err := os.Stat(filepath.Join(dir, "bridge-heartbeat.json"))
	return err == nil && time.Since(at.ModTime()) < heardIn
}

// Open opens a project in Premiere, which has to be running, and puts it in front. Others that are open stay open.
func (p *Program) Open(ctx context.Context, file string) error {
	var got any
	return p.ask(ctx, "open_project", map[string]string{"path": file}, &got)
}

// Save saves the project that is open, if it is this one.
func (p *Program) Save(ctx context.Context, project string) error {
	var got any
	return p.ask(ctx, "save_project", map[string]string{"expected_project_path": project}, &got)
}
