package shoots

import (
	"cmp"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Got is how far a recording has come since it was made: its clips, its sync, and the copies kept somewhere else.
type Got struct {
	Clips   string  `json:"clips,omitempty"` // "in", "coming", or "waiting" for somebody to bring them in. Nothing if it isn't known
	Synced  bool    `json:"synced,omitempty"`
	Drive   string  `json:"drive,omitempty"`    // "in" or "going"
	DriveAt float64 `json:"drive_at,omitempty"` // how much of it, from 0 to 1, while it is going
	// Every file of it is in the person's Drive, and was looked for there afterwards
	BackedUp bool `json:"backed_up,omitempty"`
}

// Got reads it from the steps the apps have written down. What nobody wrote down isn't claimed.
func (s Shoot) Got() Got {
	g := Got{BackedUp: s.BackedUp > 0}
	if s.Clips > 0 { // copied in by hand
		g.Clips, g.Synced = "in", s.Status == Ready
		return g
	}
	for _, st := range s.Steps {
		switch st.Step {
		case "ingest":
			switch st.State {
			case "done":
				g.Clips = "in"
			case "running":
				g.Clips = "coming"
			case "waiting", "failed":
				g.Clips = "waiting"
			}
		case "conform", "sync": // either makes a timeline with everything in its place
			g.Synced = g.Synced || st.State == "done"
		case "deliver":
			switch st.State {
			case "done":
				g.Drive = "in"
			case "running":
				g.Drive, g.DriveAt = "going", st.Progress
			}
		}
	}
	if g.Clips == "" && g.Synced {
		g.Clips = "in"
	}
	return g
}

// Films are one camera's clips of a recording, to look at.
type Films struct {
	Camera string `json:"camera"`
	Clips  []Film `json:"clips"`
}

// Film is a clip to look at: the camera's own small copy of it if there is one, or else the clip itself.
type Film struct {
	Name  string `json:"name"`
	Small bool   `json:"small"`
	file  string // in the shoot's folder, with forward slashes
}

// What a page can play. Others are only shown by their small copies.
var pageCan = []string{".mp4", ".m4v", ".mov", ".webm"}

// Where the small copies of a folder's clips are: PiPrompter's, the camera card's own, AnySync's.
var smallIn = []string{"Proxy", "../SUB", "Proxies"}

// FilmsOf gives the clips of a recording that a page can play, camera by camera in the order the shoot has them.
func FilmsOf(dir string) []Films {
	out := []Films{}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return out
	}
	defer root.Close()
	var about struct {
		Devices []struct {
			Kind   string `json:"kind"`
			Name   string `json:"name"`
			Folder string `json:"folder"`
		} `json:"devices"`
	}
	readIn(root, "shoot.json", &about)
	for _, d := range about.Devices {
		if d.Kind != "camera" || d.Folder == "" {
			continue
		}
		if clips := filmsIn(root, path.Clean(d.Folder)); len(clips) > 0 {
			out = append(out, Films{d.Name, clips})
		}
	}
	if len(out) > 0 {
		return out
	}
	// Nothing says which folder is which camera's: each folder with clips in it is one
	n := 0
	fs.WalkDir(root.FS(), ".", func(at string, e fs.DirEntry, err error) error {
		if n++; n > maxFiles {
			return fs.SkipAll
		}
		if err != nil || !e.IsDir() {
			return nil
		}
		if at != "." && (strings.HasPrefix(e.Name(), ".") || strings.Count(at, "/") >= maxDepth || slices.ContainsFunc(smallIn, func(s string) bool { return strings.EqualFold(path.Base(s), e.Name()) })) {
			return fs.SkipDir
		}
		if clips := filmsIn(root, at); len(clips) > 0 {
			name := e.Name()
			if at == "." {
				name = filepath.Base(dir)
			}
			out = append(out, Films{name, clips})
		}
		return nil
	})
	return out
}

func filmsIn(root *os.Root, folder string) []Film {
	in := func(folder string) []string {
		f, err := root.Open(filepath.FromSlash(folder))
		if err != nil {
			return nil
		}
		defer f.Close()
		entries, _ := f.ReadDir(-1)
		names := []string{}
		for _, e := range entries {
			if e.Type().IsRegular() && !strings.HasPrefix(e.Name(), ".") && slices.Contains(clips, strings.ToLower(filepath.Ext(e.Name()))) {
				names = append(names, e.Name())
			}
		}
		return names
	}
	stem := func(name string) string { return strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name))) }
	small := map[string]string{} // the stem of a clip -> its small copy
	for _, s := range smallIn {
		at := path.Join(folder, s)
		for _, name := range in(at) {
			if !slices.Contains(pageCan, strings.ToLower(filepath.Ext(name))) {
				continue
			}
			of := stem(name)
			if len(of) > 3 && of[len(of)-3] == 's' && strings.Trim(of[len(of)-2:], "0123456789") == "" {
				of = of[:len(of)-3] // C0001S03.MP4 is C0001.MP4's
			}
			of = strings.TrimSuffix(of, "_proxy")
			if small[of] == "" {
				small[of] = path.Join(at, name)
			}
		}
	}
	out := []Film{}
	for _, name := range in(folder) {
		if s := small[stem(name)]; s != "" {
			out = append(out, Film{name, true, s})
		} else if slices.Contains(pageCan, strings.ToLower(filepath.Ext(name))) {
			out = append(out, Film{name, false, path.Join(folder, name)})
		}
	}
	slices.SortFunc(out, func(a, b Film) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

// OpenFilm opens one of them, by its camera and its place there. Nothing outside the shoot's folder can be opened.
func OpenFilm(dir string, camera, clip int) (io.ReadSeekCloser, fs.FileInfo, error) {
	all := FilmsOf(dir)
	if camera < 0 || camera >= len(all) || clip < 0 || clip >= len(all[camera].Clips) {
		return nil, nil, fs.ErrNotExist
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	f, err := root.Open(filepath.FromSlash(all[camera].Clips[clip].file))
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, nil, fs.ErrNotExist
	}
	return f, info, nil
}
