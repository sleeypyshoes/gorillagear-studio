package hub

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
)

// What comes after a recording, for an AI: which read of a line is used, what goes by itself, and clearing footage that is uploaded.

func (a asker) afterTools() []mcp.Tool {
	return []mcp.Tool{
		{Name: "choose_read", Title: "Choose the read of a line", Required: []string{"line", "read"},
			Description: "Use another read of a line in the edit, in place of the one the prompter chose. check_recording with all_lines lists the reads of each line that has more than one. This puts the recording on the prompter. An edit made before has to be made again.",
			Input: object{"session": text("The recording's id. Leave it out for the one on the prompter"), "line": whole("The line's number, from check_recording"),
				"read": whole("The number of the read, which check_recording calls take")}, Do: withArgs(a.chooseRead)},
		{Name: "adjust_sync", Title: "Move a camera or a clip in a sync", Required: []string{"shoot", "what"},
			Description: "Once a shoot is synced, move a whole camera or recorder, or one clip, by a set amount, and make AnySync's timelines again. Moving it back the same amount undoes it, and so does syncing again from the start. An editor that has the old timeline open keeps it: the new one has to be imported. This is AnySync's sync, not the edit PiPrompter makes.",
			Input: object{"shoot": text(shootOrFolder), "what": text("The camera's or recorder's name in the sync, such as Wide, or a clip's file name, such as C0001.MP4"),
				"frames": number("How many frames later. Less than 0 is earlier. Give this or seconds"), "seconds": number("How many seconds later. Less than 0 is earlier")}, Do: withArgs(a.adjustSync)},
		{Name: "after_filming", Title: "Choose what happens after filming", Required: []string{"mode"},
			Description: "Automatic copies the clips, makes the edit and uploads it by itself, for what is filmed from now on, so only when the person asks for it. Manual waits until they start each one.",
			Input:       object{"mode": pick("Which", "automatic", "manual")}, Do: withArgs(a.afterFilming)},
		{Name: "clear_footage", Title: "Delete uploaded footage", Required: []string{"do"}, Risky: true,
			Description: "Find recordings whose footage is all on Google Drive, and put them in the recycle bin. First list, then check one, which compares every file with the Drive and takes a while: list again to see how it went. Only one that is safe can be cleared, and only when the person asks for it. The first clear only gives you a code: tell them what would go and how big it is, and call it again with the code once they have said yes to that in the chat. The files stay until empty_bin, and restore brings them back.",
			Input:       object{"do": pick("What to do", "list", "check", "clear"), "session": text("The recording's id, to check or clear it"), "code": text("From the first clear, once the person has said yes in the chat")}, Do: withArgs(a.clearFootage)},
	}
}

func (a asker) chooseRead(ctx context.Context, args struct {
	Session string `json:"session"`
	Line    int    `json:"line"`
	Read    int    `json:"read"`
}) (any, error) {
	var got object
	err := a.assistDo(ctx, "use_take", object{"recording": args.Session, "line": args.Line, "take": args.Read}, &got)
	if err == nil {
		got["next"] = "If the edit was made already, make it again: work_on_session with edit, then make_edit for the project with fresh."
	}
	return a.did(fmt.Sprintf("Use read %d of line %d", args.Read, args.Line), got, err)
}

func (a asker) afterFilming(ctx context.Context, args struct {
	Mode string `json:"mode"`
}) (any, error) {
	mode := map[string]string{"automatic": "auto", "manual": "manual"}[args.Mode]
	if mode == "" {
		return nil, mcp.Refusal("Pick automatic or manual.")
	}
	do := func(ctx context.Context) (any, error) {
		err := a.app(ctx, thePrompter, "POST", "/footage", object{"after": mode}, nil)
		return object{"after_filming": args.Mode}, err
	}
	if mode == "auto" {
		return a.wait("after filming", "set After filming to Automatic", "From now on it copies the clips, makes the edit and uploads it by itself.", do)
	}
	said, err := do(ctx)
	return a.did("Set After filming to Manual", said, err)
}

const (
	movesFrom  = "0.21.0"         // the first AnySync that can move a clip
	adjustWait = 45 * time.Second // how long the AI is kept waiting for a move: it takes seconds, unless something is recording
)

func (a asker) adjustSync(ctx context.Context, args struct {
	Shoot   string  `json:"shoot"`
	What    string  `json:"what"`
	Frames  float64 `json:"frames"`
	Seconds float64 `json:"seconds"`
}) (any, error) {
	what := strings.TrimSpace(args.What)
	if what == "" || (args.Frames == 0) == (args.Seconds == 0) {
		return nil, mcp.Refusal("Say what to move, and how far: in frames or in seconds, not both.")
	}
	s, loose, err := a.toWorkOn(args.Shoot)
	if err != nil {
		return nil, err
	}
	app, ok := find(a.Apps(ctx), "anysync")
	if !ok || !app.Installed || len(app.Launch) == 0 {
		return nil, errNoAnySync
	}
	if older(app.Version, movesFrom) {
		return nil, mcp.Refusal(fmt.Sprintf("AnySync %s on %s is too old for that: it needs %s or newer. Tell the person to update it there.", app.Version, a.name(), movesFrom))
	}
	if loose && older(app.Version, foldersFrom) {
		return nil, tooOldForFolders(app.Version, a.name())
	}
	if a.syncJobs.has(s.Dir) {
		return nil, errAtWork
	}
	made := lastSynced(s.Dir)
	if made.IsZero() {
		return nil, mcp.Refusal("AnySync hasn't synced that shoot yet, so there is nothing to move. sync_shoot does that.")
	}
	by, unit, size := args.Frames, "f", args.Frames
	if by == 0 {
		by, unit, size = args.Seconds, "", args.Seconds
	}
	a.syncMu.Lock()
	if asked := a.synced[s.Dir]; time.Since(asked) < syncAgain && !made.After(asked) {
		a.syncMu.Unlock()
		return nil, mcp.Refusal("AnySync is still working on that shoot. Try again when it has finished.")
	}
	if a.synced == nil {
		a.synced = map[string]time.Time{}
	}
	a.synced[s.Dir] = time.Now()
	a.syncMu.Unlock()

	type answer struct {
		Result string   `json:"result"`
		Notes  []string `json:"notes"`
	}
	done := make(chan answer, 1)
	go func() {
		var got answer
		with := append(slices.Clone(app.Launch[1:]), "--sync", s.Dir, "--move", what+"="+strconv.FormatFloat(by, 'f', -1, 64)+unit)
		if loose {
			with = append(with, "--keep")
		}
		line, err := a.last(app.Launch[0], with...)
		if err != nil || json.Unmarshal([]byte(line), &got) != nil {
			got = answer{Result: "stopped", Notes: []string{"AnySync couldn't be started."}}
		}
		a.syncMu.Lock()
		delete(a.synced, s.Dir)
		a.syncMu.Unlock()
		done <- got
	}()
	words := "frames"
	if unit == "" {
		words = "seconds"
	}
	way := "later"
	if size < 0 {
		size, way = -size, "earlier"
	}
	did := fmt.Sprintf("Move %s in “%s” %s %s %s", short(what, 60), short(s.Name, 60), strconv.FormatFloat(size, 'f', -1, 64), words, way)
	select {
	case got := <-done:
		if got.Result == "stopped" {
			return a.did(did, nil, mcp.Refusal("Nothing was moved. AnySync said: "+clean(strings.Join(got.Notes, " "))))
		}
		out := object{"moved": true, "next": "The new timelines are in its folder. An editor that has the old one open needs the new one imported."}
		if len(got.Notes) > 0 {
			out["notes"] = got.Notes
		}
		return a.did(did, out, nil)
	case <-time.After(adjustWait):
	case <-ctx.Done():
	}
	return a.did(did, object{"started": true, "next": "It isn't finished yet. AnySync waits while anything records, and does it by itself afterwards. Don't ask for it again: that would move it twice."}, nil)
}

// older says whether a version such as 0.9.1 comes before another. One that can't be read does.
func older(version, than string) bool {
	a, b := strings.Split(version, "."), strings.Split(than, ".")
	for i := range b {
		if i >= len(a) {
			return true
		}
		x, err := strconv.Atoi(a[i])
		y, _ := strconv.Atoi(b[i])
		if err != nil || x != y {
			return err != nil || x < y
		}
	}
	return false
}

// lastSynced is when AnySync last saved its sync of a shoot, or no time at all.
func lastSynced(dir string) (at time.Time) {
	inside, _ := os.ReadDir(dir)
	for _, f := range inside {
		if i, err := os.Stat(filepath.Join(dir, f.Name(), "AnySync", "sync.json")); err == nil && i.ModTime().After(at) {
			at = i.ModTime()
		}
	}
	return at
}

// toClear is footage the person is being asked about in the chat.
type toClear struct {
	code  string
	size  int64
	given time.Time
}

type clearable struct {
	Stamp   string   `json:"stamp"`
	Place   string   `json:"place"`
	Name    string   `json:"name"`
	Where   string   `json:"where"`
	Bytes   int64    `json:"bytes"`
	Sent    bool     `json:"sent"`
	State   string   `json:"state"`
	Why     string   `json:"why"`
	Missing []string `json:"missing"`
}

func (a asker) clearFootage(ctx context.Context, args struct {
	Do      string `json:"do"`
	Session string `json:"session"`
	Code    string `json:"code"`
}) (any, error) {
	var got struct {
		Shoots []clearable `json:"shoots"`
	}
	if err := a.app(ctx, thePrompter, "GET", "/clearing", nil, &got); err != nil {
		return nil, err
	}
	if args.Do == "list" {
		out := []object{}
		for _, s := range got.Shoots {
			o := object{"session": s.Stamp, "name": s.Name, "kept_on": s.Where, "size": gigabytes(s.Bytes), "uploaded": s.Sent, "state": clearingState(s.State)}
			if s.Why != "" {
				o["why_not"] = s.Why
			}
			if len(s.Missing) > 0 {
				o["not_on_the_drive"] = s.Missing
			}
			out = append(out, o)
		}
		return object{"recordings": out}, nil
	}
	i := slices.IndexFunc(got.Shoots, func(s clearable) bool { return s.Stamp == args.Session })
	if i < 0 {
		return nil, mcp.Refusal("There's no footage to clear for a recording with that id. List them first.")
	}
	one := got.Shoots[i]
	name, which := "“"+short(one.Name, 60)+"”", []object{{"place": one.Place, "stamp": one.Stamp}}
	switch args.Do {
	case "check":
		err := a.app(ctx, thePrompter, "POST", "/clearing", object{"do": "check", "shoots": which}, nil)
		return a.did("Check that "+name+" is all uploaded", object{"checking": err == nil, "next": "List again in a while: its state says whether it is safe to clear."}, err)
	case "clear":
		if one.State != "safe" {
			return nil, mcp.Refusal("It hasn't been found safe to clear. Check it first, and list to see how that went.")
		}
		if a.who.Can == connect.All {
			key, now := a.who.ID+" "+one.Place+" "+one.Stamp, time.Now()
			was, _ := a.toClear.LoadAndDelete(key)
			if c, ok := was.(toClear); !ok || args.Code == "" || args.Code != c.code || c.size != one.Bytes || now.Sub(c.given) > askFor {
				c = toClear{strings.ToLower(rand.Text()[:8]), one.Bytes, now}
				a.toClear.Store(key, c)
				return object{"cleared": false, "code": c.code, "would_delete": one.Name, "size": gigabytes(one.Bytes),
					"next": "Nothing has been deleted. Say to the person which recording this is and how big, that it is all on Google Drive, and that it goes in the recycle bin. Only if they then say yes, call this again with the code."}, nil
			}
		}
		return a.wait("clear "+one.Stamp, "delete "+name, gigabytes(one.Bytes)+". It was checked and is all on Google Drive. It goes in the recycle bin.", func(ctx context.Context) (any, error) {
			var done struct {
				Freed   int64 `json:"freed"`
				Cleared int   `json:"cleared"`
			}
			if err := a.app(ctx, thePrompter, "POST", "/clearing", object{"do": "clear", "shoots": which}, &done); err != nil {
				return nil, err
			}
			if done.Cleared == 0 {
				return nil, mcp.Refusal("It wasn't all cleared, because something had changed. List them to see why.")
			}
			return object{"cleared": one.Name, "freed": gigabytes(done.Freed), "says": "It is in the recycle bin, and its files are still here. empty_bin frees the room."}, nil
		})
	}
	return nil, mcp.Refusal("Pick list, check or clear.")
}

func clearingState(state string) string {
	switch state {
	case "safe":
		return "safe to clear"
	case "not":
		return "not safe to clear"
	case "":
		return "not checked"
	}
	return state
}

func gigabytes(n int64) string { return fmt.Sprintf("%.1f GB", float64(n)/1e9) }
