package hub

import (
	"context"
	"crypto/rand"
	"fmt"
	"slices"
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
		{Name: "after_filming", Title: "Choose what happens after filming", Required: []string{"mode"},
			Description: "Automatic copies the clips, makes the edit and uploads it by itself, for what is filmed from now on, so only when the person asks for it. Manual waits until they start each one.",
			Input:       object{"mode": pick("Which", "automatic", "manual")}, Do: withArgs(a.afterFilming)},
		{Name: "clear_footage", Title: "Clear uploaded footage", Required: []string{"do"}, Risky: true,
			Description: "Free space by deleting a recording's footage from this machine once all of it is on Google Drive. First list, then check one, which compares every file with the Drive and takes a while: list again to see how it went. Only one that is safe can be cleared, and only when the person asks for it. The first clear only gives you a code: tell them what would go and how big it is, and call it again with the code once they have said yes to that in the chat. It can't be undone here.",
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
		got["next"] = "If the edit was made already, make it again: work_on_session with edit, then make_edit for the project."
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
					"next": "Nothing has been deleted. Say to the person which recording this is and how big, and that it is all on Google Drive but can't be undone on this machine. Only if they then say yes, call this again with the code."}, nil
			}
		}
		return a.wait("clear "+one.Stamp, "delete the footage of "+name+" from this machine", gigabytes(one.Bytes)+". It was checked and is all on Google Drive. It is checked once more before anything goes.", func(ctx context.Context) (any, error) {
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
			return object{"cleared": one.Name, "freed": gigabytes(done.Freed)}, nil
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
