package shoots

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Footage is the status of a folder of clips that somebody copied in by hand.
// It has no shoot.json, so all that is known is its name, its clips and when
// they were filmed.
const Footage = "footage"

const (
	lookAgain = 30 * time.Second // walking folders is slow on a memory card
	settled   = 2 * time.Minute  // a folder that changed since may still be being copied
	maxFiles  = 5000
	maxDepth  = 6
)

var clips = []string{".mp4", ".mov", ".mxf", ".mts", ".m2ts", ".m4v", ".avi", ".mkv", ".insv", ".360", ".braw", ".crm"}

type footage struct {
	looked time.Time
	shoot  Shoot
	ok     bool
}

// Footage returns the folders of clips that have no shoot.json, in no order.
// PiPrompter's own folders are left out: it writes their shoot.json when it is
// ready to. So is a project's folder: its parts' folders are looked in instead.
func (l *Lister) Footage(roots []string) []Shoot {
	l.mu.Lock()
	defer l.mu.Unlock()
	found, seen, now := []Shoot{}, map[string]footage{}, l.now()
	for _, root := range homes(roots) {
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			dir := filepath.Join(root, e.Name())
			if _, done := seen[dir]; done || !e.IsDir() || strings.HasPrefix(e.Name(), ".") || changed(filepath.Join(dir, "shoot.json")) != "-" || ProjectOf(dir) != "" {
				continue
			}
			f, ok := l.footage[dir]
			if !ok || now.Sub(f.looked) >= lookAgain || now.Before(f.looked) {
				was := f.ok
				f = footage{looked: now}
				f.shoot, f.ok = lookIn(dir, now, was)
			}
			seen[dir] = f
			if f.ok {
				found = append(found, f.shoot)
			}
		}
	}
	l.footage = seen
	return found
}

// lookIn reads one folder. One that was listed already stays, although it changes:
// that may be AnySync at work in it.
func lookIn(dir string, now time.Time, listed bool) (Shoot, bool) {
	sum := sha256.Sum256([]byte(dir))
	s := Shoot{Key: hex.EncodeToString(sum[:8]), Name: filepath.Base(dir), Status: Footage, Dir: dir,
		Steps: []Step{}, Notes: []string{}, Devices: []Device{}, Takes: []Take{}}
	files, copying, own := 0, false, false
	filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil // that part can't be read, but the rest might be
		}
		name := strings.ToLower(e.Name())
		if e.IsDir() {
			rel, _ := filepath.Rel(dir, path)
			if path != dir && (strings.HasPrefix(name, ".") || strings.Count(filepath.ToSlash(rel), "/") >= maxDepth) {
				return fs.SkipDir
			}
			if info, err := e.Info(); err == nil && now.Sub(info.ModTime()).Abs() < settled {
				copying = true
			}
			return nil
		}
		if files++; files > maxFiles {
			return fs.SkipAll
		}
		if strings.HasPrefix(name, "session_") && strings.HasSuffix(name, ".json") {
			own = true
			return fs.SkipAll
		}
		if !e.Type().IsRegular() || strings.HasPrefix(name, ".") || !slices.Contains(clips, filepath.Ext(name)) {
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return nil
		}
		// A clip's own time is when it ended, near enough, and copying keeps it.
		if at := info.ModTime().UnixMilli(); s.Clips == 0 || at < s.Started {
			s.Started = at
		}
		s.Clips++
		return nil
	})
	if own || s.Clips == 0 {
		return Shoot{}, false
	}
	if Timelined(dir) {
		s.Status = Ready
	} else if copying && !listed {
		return Shoot{}, false
	}
	return s, true
}

// Timelined says whether a shoot has a timeline that can be put with others.
func Timelined(dir string) bool {
	return slices.ContainsFunc(Timelines(dir), func(path string) bool { return strings.EqualFold(filepath.Ext(path), ".xml") })
}
