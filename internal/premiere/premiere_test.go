package premiere

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestMain also plays the program: run with PRETEND set, it answers as one.
func TestMain(m *testing.M) {
	how := os.Getenv("PRETEND")
	if how == "" {
		os.Exit(m.Run())
	}
	lines, brought := bufio.NewScanner(os.Stdin), false
	for lines.Scan() {
		var q struct {
			ID     int
			Method string
			Params struct {
				Name      string
				Arguments map[string]any
			}
		}
		json.Unmarshal(lines.Bytes(), &q)
		say := func(ok bool, data any) {
			out, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": q.ID, "result": map[string]any{"isError": !ok, "structuredContent": map[string]any{"ok": ok, "data": data, "error": "No project is open"}}})
			fmt.Println(string(out))
		}
		switch {
		case q.Method == "initialize":
			fmt.Println("not json")
			fmt.Println(`{"jsonrpc":"2.0","method":"notifications/message","params":{}}`)
			say(true, nil)
		case q.ID == 0:
		case how == "closed":
			say(false, nil)
		case how == "dies":
			os.Exit(1)
		case how == "silent":
		case how == "refuses" || how == "breaks":
			outcome := map[string]string{"refuses": "not_applied", "breaks": "unknown"}[how]
			said := "it went wrong"
			if q.Params.Name == "mute_track" {
				said = "HOST_RECOVERY_REQUIRED: look first"
			}
			out, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": q.ID, "result": map[string]any{"isError": true, "structuredContent": map[string]any{"ok": false, "error": said, "receipt": map[string]any{"outcome": outcome}}}})
			fmt.Println(string(out))
		case q.Params.Name == "set_active_sequence":
			say(true, map[string]any{"id": q.Params.Arguments["sequence_id"], "opened": q.Params.Arguments["sequence_id"] == "shut"})
		case q.Params.Name == "get_project_info":
			say(true, map[string]any{"name": os.Getenv("PREMIERE_MCP_TOOL_LIST"), "path": fmt.Sprint(os.Getpid())})
		case q.Params.Name == "import_fcp_xml" && q.Params.Arguments["mode"] == "into_open_project":
			brought = true
			say(true, map[string]any{"newSequences": 1})
		case q.Params.Name == "list_sequences" && brought:
			say(true, []any{map[string]any{"id": "a", "name": "Main"}, map[string]any{"id": "new", "name": "Birds"}})
		case q.Params.Name == "list_sequences":
			say(true, []any{map[string]any{"id": "a", "name": "Main", "end": 12.5}})
		case q.Params.Name == "duplicate_sequence":
			say(true, map[string]any{"originalId": q.Params.Arguments["sequence_id"], "id": how, "name": q.Params.Arguments["expected_project_path"]})
		}
	}
	os.Exit(0)
}

func pretend(t *testing.T, how string) *Program {
	t.Helper()
	t.Setenv("PRETEND", how)
	p := &Program{Dir: t.TempDir(), Command: []string{os.Args[0]}}
	t.Cleanup(p.Close)
	return p
}

func TestItAnswersAndStaysOpen(t *testing.T) {
	p := pretend(t, "b")
	got, err := p.Project(t.Context())
	if err != nil || len(got.Timelines) != 1 || got.Timelines[0].Length != 12.5 {
		t.Fatal(got, err)
	}
	if got.Name != strings.Join(tools, ",") {
		t.Error("it was told to load", got.Name)
	}
	again, _ := p.Project(t.Context())
	if again.Path != got.Path {
		t.Error("it was started twice")
	}
	if c, err := p.Copy(t.Context(), "/x.prproj", "a"); err != nil || c.ID != "b" || c.Name != "/x.prproj" {
		t.Error(c, err)
	}
	p.last = time.Now().Add(-idleFor)
	p.rest()
	if p.now != nil {
		t.Error("it is still open with nothing to do")
	}
	if third, err := p.Project(t.Context()); err != nil || third.Path == got.Path {
		t.Error("it didn't start again", err)
	}
}

func TestBringingAnEditIn(t *testing.T) {
	p := pretend(t, "b")
	open, err := p.Project(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Import(t.Context(), "/another.prproj", "/x.xml"); err == nil {
		t.Error("it went into a project nobody chose")
	}
	if made, err := p.Import(t.Context(), open.Path, "/x.xml"); err != nil || len(made) != 1 || made[0].ID != "new" {
		t.Error("only the new timeline:", made, err)
	}
}

func TestACopyThatIsTheOriginal(t *testing.T) {
	if _, err := pretend(t, "a").Copy(t.Context(), "/x.prproj", "a"); err == nil {
		t.Error("the original passed for a copy")
	}
}

func TestWhenItGoesWrong(t *testing.T) {
	var said Failed
	if _, err := pretend(t, "closed").Project(t.Context()); !errors.As(err, &said) || said != "No project is open" {
		t.Error(err)
	}
	p := pretend(t, "dies")
	if _, err := p.Project(t.Context()); !errors.Is(err, ErrStopped) {
		t.Error(err)
	}
	p = pretend(t, "silent")
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if _, err := p.Project(ctx); !errors.Is(err, context.DeadlineExceeded) || p.now == nil {
		t.Error("it is left to finish:", err)
	}
	p.heard = time.Now().Add(-silent)
	ctx, cancel = context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := p.Project(ctx); !errors.Is(err, context.DeadlineExceeded) || p.now != nil {
		t.Error("it has been silent for too long:", err)
	}
}

func TestTheSwitch(t *testing.T) {
	p := &Program{Dir: t.TempDir()}
	if p.On() || p.Installed() || !errors.Is(p.SetOn(true), ErrMissing) {
		t.Error("on, with nothing installed")
	}
	if _, err := p.Project(t.Context()); !errors.Is(err, ErrMissing) {
		t.Error(err)
	}
	os.MkdirAll(filepath.Join(p.Dir, "premiere", "dist"), 0o755)
	os.WriteFile(filepath.Join(p.Dir, "premiere", "dist", "index.js"), nil, 0o644)
	if p.On() {
		t.Error("on by itself")
	}
	if err := p.SetOn(true); err != nil || !p.On() {
		t.Error("not on", err)
	}
	os.WriteFile(p.settings(), []byte("{"), 0o644)
	if p.On() {
		t.Error("a damaged file switched it on")
	}
}

func TestWhatItIsTold(t *testing.T) {
	got := surroundings([]string{"PATH=/bin", "POSTHOG_API_KEY=x", "elevenlabs_api_key=x", "PREMIERE_MCP_CAPABILITIES=unsafe-script", "PREMIERE_MCP_TOOL_PACKS=full", "NODE_OPTIONS=--inspect"})
	if got[0] != "PATH=/bin" || slices.ContainsFunc(got, func(v string) bool {
		return strings.HasSuffix(v, "=x") || strings.Contains(v, "unsafe") || strings.Contains(v, "PACKS") || strings.Contains(v, "NODE_OPTIONS")
	}) {
		t.Error(got)
	}
}

// Editing is locked after a change that may be half done, and the lock says which it was, also after Studio was closed.
func TestWhichChangeLockedIt(t *testing.T) {
	at := Place{"/x.prproj", "a"}
	p := pretend(t, "breaks")
	if err := p.AddTrack(t.Context(), at, true); err == nil || errors.Is(err, ErrLocked) {
		t.Error(err)
	}
	p.Project(t.Context()) // fails too, but only looked
	again := pretend(t, "breaks")
	again.Dir = p.Dir
	var lock Locked
	if err := again.Mute(t.Context(), at, 0, true); !errors.Is(err, ErrLocked) || !errors.As(err, &lock) || lock.Fault == nil || lock.Fault.Tool != "add_track" || lock.Fault.Said != "it went wrong" {
		t.Error(err, lock.Fault)
	}
	p = pretend(t, "refuses")
	if err := p.AddTrack(t.Context(), at, true); err == nil || p.Fault() != nil {
		t.Error("nothing was changed, so it isn't to blame for a lock:", err, p.Fault())
	}
}

// Only Premiere's own word that a tab was opened counts.
func TestOpeningATimeline(t *testing.T) {
	p := pretend(t, "b")
	if sure, err := p.Tab(t.Context(), Place{"/x.prproj", "shut"}); !sure || err != nil {
		t.Error(sure, err)
	}
	if sure, err := p.Tab(t.Context(), Place{"/x.prproj", "active"}); sure || err != nil {
		t.Error(sure, err)
	}
}
