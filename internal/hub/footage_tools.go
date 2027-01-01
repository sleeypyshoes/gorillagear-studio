package hub

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
)

// Any folder of footage, for an AI: synced by AnySync as one of Studio's own shoots is, and made into the review video for
// producers and directors. A shoot has its progress in its own folder, for everybody to see. These have nowhere to keep it, so it
// is kept here until Studio is closed. They are done one after the other: five days of filming at once would stop the computer.

const (
	foldersFrom   = "0.29.0" // the first AnySync that keeps the sync of any folder and makes the review video with no window
	busySyncing   = "AnySync is syncing footage or making a review video. Try again once it has finished."
	mostFootage   = 30 // how many jobs are remembered
	shootOrFolder = "The shoot's key, from studio_status, or the full path of any folder of footage on that machine, such as D:\\Footage\\Day 2"
	errAtWork     = mcp.Refusal("AnySync is working on that folder already, or it is waiting its turn. sync_progress says how far it is.")
)

type footageTrack struct {
	Name    string  `json:"name"`
	Kind    string  `json:"kind"`
	Clips   int     `json:"clips"`
	Synced  int     `json:"synced"`
	Seconds float64 `json:"seconds"`
}

// footageLine is one line of what AnySync says: how far it is, or at the end what came of it.
type footageLine struct {
	Step     string         `json:"step"`
	Progress float64        `json:"progress"`
	Left     float64        `json:"left"`
	Paused   string         `json:"paused"`
	Result   string         `json:"result"`
	Notes    []string       `json:"notes"`
	Files    []string       `json:"files"`
	Tracks   []footageTrack `json:"tracks"`
	Review   string         `json:"review"`
}

type footageJob struct {
	id       string
	dir      string
	what     string
	args     []string
	review   bool
	stopFile string
	running  bool
	stopping bool
	asked    time.Time
	ended    time.Time
	said     footageLine
}

type footageJobs struct {
	mu   sync.Mutex
	list []*footageJob // as they were asked for
}

func (f *footageJobs) busy() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.ContainsFunc(f.list, func(j *footageJob) bool { return j.ended.IsZero() })
}

// has says whether a folder is being worked on, or waits for it.
func (f *footageJobs) has(dir string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.holds(dir)
}

func (f *footageJobs) holds(dir string) bool {
	return slices.ContainsFunc(f.list, func(j *footageJob) bool { return j.ended.IsZero() && samePlace(j.dir, dir) })
}

func samePlace(a, b string) bool {
	if runtime.GOOS == "linux" {
		return a == b
	}
	return strings.EqualFold(a, b)
}

// insideOf says whether a path is a folder or somewhere in it.
func insideOf(folder, path string) bool {
	folder = strings.TrimRight(folder, `/\`) + string(filepath.Separator)
	path += string(filepath.Separator)
	return len(path) >= len(folder) && samePlace(path[:len(folder)], folder)
}

func (h *Hub) footageTools(who connect.AI) []mcp.Tool {
	a := asker{h, who}
	list := []mcp.Tool{{Name: "sync_progress", Title: "See how a sync or review video is getting on", Reads: true,
		Description: "The folders of footage and the review videos AnySync was asked for with sync_shoot and make_review_video since Studio was opened, newest first: how far each is, the minutes left of a review video, and once one has ended its cameras and sound recorders (tracks) with how many clips of each were synced, what to check (notes), and the full paths of the files that were made. A sync takes minutes and a review video can take as long as the footage or longer, so look now and then, not all the time.",
		Do:          plainTool(h.footageProgress)}}
	if !who.Does() {
		return list
	}
	return append(list,
		mcp.Tool{Name: "make_review_video", Title: "Make a review video", Required: []string{"shoot"},
			Description: "Have AnySync make the review video for producers and directors: one small .mp4 with every camera side by side, named, the recorders' sound, and a running timecode to give notes by. It is for one of Studio's shoots or any folder of footage, which is synced first if it hasn't been. It goes in a Review videos folder with the timelines, in place of one made before of the same timeline. It can take as long as the footage or longer, and waits while anything records: sync_progress says how far it is.",
			Input: object{"shoot": text(shootOrFolder), "height": pick("How high the picture is. Left out: 540, the quickest and smallest", "540", "720", "1080"),
				"timeline": pick("tight, which is used if it is left out, has the clips that were synced by their sound, with the gaps closed where no camera was rolling. full is the whole day", "tight", "full")}, Do: withArgs(a.makeReview)},
		mcp.Tool{Name: "stop_sync", Title: "Stop a sync or review video", Required: []string{"id"},
			Description: "Stop one that is waiting or being worked on, from sync_progress. Only when the person asks. What was already synced is kept, and no footage is touched.",
			Input:       object{"id": text("Its id, from sync_progress")}, Do: withArgs(a.stopFootage)})
}

// toWorkOn is one of Studio's shoots by its key or its folder, or else any folder of footage: loose is then true.
func (a asker) toWorkOn(what string) (s shoots.Shoot, loose bool, err error) {
	dir := strings.Trim(strings.TrimSpace(what), `"`)
	if !filepath.IsAbs(dir) {
		s, err = a.toSync(what)
		if err != nil && strings.ContainsAny(dir, `/\`) {
			err = mcp.Refusal("Give the folder's full path, as it is on " + a.name() + ".")
		}
		return s, false, err
	}
	dir = filepath.Clean(dir)
	if i, err := os.Stat(dir); err != nil || !i.IsDir() {
		return s, false, mcp.Refusal("There's no folder there on " + a.name() + ", or it can't be opened. Is its drive plugged in?")
	}
	really := dir
	if to, err := filepath.EvalSymlinks(dir); err == nil {
		really = to
	}
	for _, one := range a.listed() {
		at := one.Dir
		if to, err := filepath.EvalSymlinks(at); err == nil {
			at = to
		}
		switch {
		case samePlace(at, really):
			s, err = a.toSync(one.Key)
			return s, false, err
		case insideOf(at, really):
			return s, false, mcp.Refusal("That folder is part of the shoot “" + short(one.Name, 60) + "”. Use the whole shoot, by its key: " + one.Key + ".")
		case insideOf(really, at):
			return s, false, mcp.Refusal("That folder has shoots of Studio's own in it, such as “" + short(one.Name, 60) + "”. Do each of those by its key, from studio_status, or give the folder of one day's footage.")
		}
	}
	if !forFootage(really) || insideOf(a.Dir, really) {
		return s, false, mcp.Refusal("That isn't a folder for footage. Give the folder that holds one day's or one shoot's clips, not a whole drive, the person's whole home folder or one of the system's.")
	}
	return shoots.Shoot{Dir: dir, Name: filepath.Base(dir)}, true, nil
}

// forFootage leaves out whole drives, the person's whole home, and what belongs to the system or to other programs.
func forFootage(dir string) bool {
	if filepath.Dir(dir) == dir {
		return false
	}
	if home, err := os.UserHomeDir(); err == nil {
		if insideOf(dir, home) {
			return false
		}
		if insideOf(home, dir) {
			in, _ := filepath.Rel(home, dir)
			parts := strings.Split(filepath.ToSlash(in), "/")
			switch first := strings.ToLower(parts[0]); {
			case first == "library": // where a Mac has the cloud's folders too
				if len(parts) < 3 || parts[1] != "CloudStorage" && parts[1] != "Mobile Documents" {
					return false
				}
			case first == "appdata", first == "snap", strings.HasPrefix(first, "."):
				return false
			}
		}
	}
	system := []string{"/bin", "/boot", "/dev", "/etc", "/lib", "/proc", "/run/user", "/sbin", "/sys", "/usr", "/var/lib", "/System", "/Library", "/Applications"}
	if runtime.GOOS == "windows" {
		system = nil
		for _, name := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramData"} {
			if at := os.Getenv(name); at != "" {
				system = append(system, at)
			}
		}
	}
	return !slices.ContainsFunc(system, func(s string) bool { return insideOf(s, dir) })
}

func tooOldForFolders(version, machine string) error {
	return mcp.Refusal(fmt.Sprintf("AnySync %s on %s is too old for that: it needs %s or newer. Tell the person to update it there.", version, machine, foldersFrom))
}

func (a asker) makeReview(ctx context.Context, args struct {
	Shoot    string `json:"shoot"`
	Height   string `json:"height"`
	Timeline string `json:"timeline"`
}) (any, error) {
	height, of := cmp.Or(args.Height, "540"), cmp.Or(args.Timeline, "tight")
	if !slices.Contains([]string{"540", "720", "1080"}, height) || of != "tight" && of != "full" {
		return nil, mcp.Refusal("The height is 540, 720 or 1080, and the timeline tight or full.")
	}
	s, _, err := a.toWorkOn(args.Shoot)
	if err != nil {
		return nil, err
	}
	more := []string{"--review", height, "--review-of", of}
	if !lastSynced(s.Dir).IsZero() {
		more = append(more, "--editors", "none") // its timelines are there already
	}
	return a.queueFootage(ctx, s, "Make a review video of “"+short(s.Name, 60)+"”", true, more...)
}

// queueFootage has AnySync work on a folder once those asked for before it are done.
func (a asker) queueFootage(ctx context.Context, s shoots.Shoot, what string, review bool, more ...string) (any, error) {
	app, ok := find(a.Apps(ctx), "anysync")
	if !ok || !app.Installed || len(app.Launch) == 0 {
		return nil, errNoAnySync
	}
	if older(app.Version, foldersFrom) {
		return nil, tooOldForFolders(app.Version, a.name())
	}
	a.syncMu.Lock()
	asked := a.synced[s.Dir]
	a.syncMu.Unlock()
	if time.Since(asked) < syncAgain && !lastSynced(s.Dir).After(asked) {
		return nil, mcp.Refusal("AnySync is still working on that shoot. Try again when it has finished.")
	}
	id := strings.ToLower(rand.Text()[:8])
	j := &footageJob{id: id, dir: s.Dir, what: what, review: review, asked: time.Now(), stopFile: filepath.Join(os.TempDir(), "gorillagear-stop-"+id)}
	j.args = append(append(slices.Clone(app.Launch), "--sync", s.Dir, "--keep", "--stop-file", j.stopFile), more...)
	f := &a.syncJobs
	f.mu.Lock()
	if f.holds(s.Dir) {
		f.mu.Unlock()
		return nil, errAtWork
	}
	before := 0
	for _, o := range f.list {
		if o.ended.IsZero() {
			before++
		}
	}
	f.list = append(f.list, j)
	for i := 0; len(f.list) > mostFootage && i < len(f.list); {
		if f.list[i].ended.IsZero() {
			i++
		} else {
			f.list = slices.Delete(f.list, i, i+1)
		}
	}
	f.mu.Unlock()
	go a.nextFootage()
	out := object{"started": before == 0, "id": id, "folder": s.Dir, "next": "It works in the background and waits while anything records. sync_progress says how far it is and what was made."}
	if before > 0 {
		out["waiting_for"] = before
	}
	return a.did(what, out, nil)
}

// nextFootage begins the first one that waits, unless one is being worked on, and goes on until none is left.
func (h *Hub) nextFootage() {
	f := &h.syncJobs
	for {
		f.mu.Lock()
		i := slices.IndexFunc(f.list, func(j *footageJob) bool { return j.ended.IsZero() })
		if i < 0 || slices.ContainsFunc(f.list, func(j *footageJob) bool { return j.running }) {
			f.mu.Unlock()
			return
		}
		j := f.list[i]
		j.running = true
		f.mu.Unlock()

		h.lines(func(line string) {
			var l footageLine
			if json.Unmarshal([]byte(line), &l) != nil || l.Step == "" && l.Result == "" {
				return
			}
			f.mu.Lock()
			j.said = l
			f.mu.Unlock()
		}, j.args[0], j.args[1:]...)

		f.mu.Lock()
		if j.said.Result == "" {
			j.said = footageLine{Result: "stopped", Notes: []string{"AnySync couldn't be started, or it ended before it had finished."}}
		}
		j.running, j.ended = false, time.Now()
		f.mu.Unlock()
		os.Remove(j.stopFile)
	}
}

func (a asker) stopFootage(_ context.Context, args struct {
	ID string `json:"id"`
}) (any, error) {
	f := &a.syncJobs
	f.mu.Lock()
	defer f.mu.Unlock()
	i := slices.IndexFunc(f.list, func(j *footageJob) bool { return j.id == args.ID && j.ended.IsZero() })
	if i < 0 {
		return nil, mcp.Refusal("Nothing with that id is waiting or being worked on. sync_progress says what there is.")
	}
	j := f.list[i]
	if !j.running {
		j.ended, j.said = time.Now(), footageLine{Result: "stopped", Notes: []string{"It was stopped before its turn came."}}
		return a.did("Stop: "+j.what, object{"stopped": true}, nil)
	}
	if err := os.WriteFile(j.stopFile, nil, 0o600); err != nil {
		return a.did("Stop: "+j.what, nil, mcp.Refusal("It couldn't be told to stop, because the temporary folder can't be written to."))
	}
	j.stopping = true
	return a.did("Stop: "+j.what, object{"stopping": true, "next": "It stops within a few seconds."}, nil)
}

var footageSteps = map[string]string{"sync": "listening to the sound and lining the clips up", "conform": "making the timelines", "review": "making the review video"}

func (h *Hub) footageProgress(context.Context) (any, error) {
	f := &h.syncJobs
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []object{}
	for _, j := range slices.Backward(f.list) {
		o := object{"id": j.id, "what": j.what, "folder": j.dir, "asked": j.asked.Format("2 January 15:04")}
		switch {
		case !j.ended.IsZero():
			o["state"] = map[string]string{"ready": "finished", "check": "finished, with things to check"}[j.said.Result]
			if o["state"] == "" {
				o["state"] = "stopped before it finished"
			}
			o["ended"] = j.ended.Format("2 January 15:04")
			if len(j.said.Notes) > 0 {
				notes := []string{}
				for _, n := range j.said.Notes[:min(len(j.said.Notes), 40)] {
					notes = append(notes, short(n, 300))
				}
				o["notes"] = notes
			}
			if len(j.said.Tracks) > 0 {
				o["tracks"] = j.said.Tracks
			}
			if len(j.said.Files) > 0 {
				o["files"] = j.said.Files
			}
			if j.said.Review != "" {
				o["review_video"] = j.said.Review
			}
		case !j.running:
			o["state"] = "waiting its turn"
		case j.stopping:
			o["state"] = "stopping"
		case j.said.Paused != "":
			o["state"] = "paused while " + j.said.Paused + " is busy, such as recording. It carries on by itself"
		default:
			o["state"] = cmp.Or(footageSteps[j.said.Step], "starting")
			if j.said.Step != "" {
				o["percent_of_this_step"] = int(j.said.Progress * 100)
			}
			if j.said.Left > 0 {
				o["minutes_left"] = max(1, int(j.said.Left/60+0.5))
			}
		}
		out = append(out, o)
	}
	if len(out) == 0 {
		return object{"jobs": out, "note": "Nothing has been asked for with a folder, or as a review video, since Studio was opened."}, nil
	}
	return object{"jobs": out}, nil
}
