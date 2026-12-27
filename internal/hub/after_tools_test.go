package hub

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func TestAnAIAfterFilming(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Record)
	asked := pretendApp(t, h, "piprompter", map[string]string{
		"/assist/do": `{"line":2,"take":1,"says":"Hello."}`, "/footage": `{}`,
		"/clearing": `{"shoots":[{"stamp":"a","place":"/m","name":"Safe one","bytes":2500000000,"sent":true,"state":"safe"},{"stamp":"b","place":"/m","name":"Other","bytes":1,"state":"","why":"Not uploaded yet"}]}`,
	})
	for _, c := range []struct{ tool, args, want string }{
		{"choose_read", `{"line":2,"read":1}`, "make it again"},
		{"after_filming", `{"mode":"manual"}`, "manual"},
		{"clear_footage", `{"do":"list"}`, "2.5 GB"},
		{"clear_footage", `{"do":"list"}`, "Not uploaded yet"},
		{"clear_footage", `{"do":"check","session":"b"}`, "List again"},
	} {
		if said, ok := use(t, h, key, c.tool, c.args); !ok || !strings.Contains(said, c.want) {
			t.Error(c.tool, c.args, said)
		}
	}
	before := len(*asked)
	// Recording without asking isn't leave to upload or delete.
	for tool, args := range map[string]string{"after_filming": `{"mode":"automatic"}`, "clear_footage": `{"do":"clear","session":"a"}`} {
		if said, ok := use(t, h, key, tool, args); !ok || !strings.Contains(said, "request") {
			t.Error("it waits for a yes:", tool, said)
		}
	}
	for tool, args := range map[string]string{"clear_footage": `{"do":"clear","session":"b"}`, "after_filming": `{"mode":"x"}`} {
		if said, ok := use(t, h, key, tool, args); ok {
			t.Error(tool, said)
		}
	}
	if len(*asked) != before {
		t.Error("nothing may be done before the yes:", (*asked)[before:])
	}

	// One that does what it is asked checks in the chat before footage goes
	key = connectAI(t, h, connect.All)
	said, _ := use(t, h, key, "clear_footage", `{"do":"clear","session":"a"}`)
	var first struct{ Code string }
	json.Unmarshal([]byte(said), &first)
	if first.Code == "" || !strings.Contains(said, "2.5 GB") || len(*asked) != before {
		t.Fatal("nothing goes the first time:", said)
	}
	if said, _ := use(t, h, key, "clear_footage", `{"do":"clear","session":"a","code":"wrong"}`); !strings.Contains(said, "Nothing has been deleted") || len(*asked) != before {
		t.Error(said)
	}
	said, _ = use(t, h, key, "clear_footage", `{"do":"clear","session":"a"}`)
	json.Unmarshal([]byte(said), &first)
	use(t, h, key, "clear_footage", `{"do":"clear","session":"a","code":"`+first.Code+`"}`)
	if len(*asked) != before+1 || !strings.Contains((*asked)[before], `"clear"`) {
		t.Error("the yes in the chat clears it, once:", (*asked)[before:])
	}
	if use(t, h, key, "clear_footage", `{"do":"clear","session":"a","code":"`+first.Code+`"}`); len(*asked) != before+1 {
		t.Error("a code works once")
	}
}

func TestAnAIMovesACameraInASync(t *testing.T) {
	h, d := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	exe, _ := os.Executable()
	launch, _ := json.Marshal([]string{exe})
	app := func(version string) {
		write(t, filepath.Join(h.Dir, "apps", "anysync.json"), `{"id":"anysync","name":"AnySync","kind":"app","version":"`+version+`","launch":`+string(launch)+`}`)
		h.forgetApps()
	}
	folder := t.TempDir()
	suite.ChangeShootFolders(h.Dir, folder, "")
	dir := filepath.Join(folder, "Bike [2]")
	write(t, filepath.Join(dir, "shoot.json"), `{"format":"shoot","version":1,"id":"x","name":"Bike"}`)
	shoot := h.lister.List([]string{folder})[0].Key
	var ran []string
	answer := `{"result":"ready","notes":[]}`
	h.last = func(_ string, args ...string) (string, error) {
		ran = append(ran, strings.Join(args, " "))
		return answer, nil
	}
	move := func(more string) (string, bool) {
		return use(t, h, key, "adjust_sync", `{"shoot":"`+shoot+`",`+more+`}`)
	}

	app("0.20.0")
	if said, ok := move(`"what":"Wide","frames":3`); ok || !strings.Contains(said, "0.21.0") {
		t.Error("an AnySync that would leave the move out:", said)
	}
	app("0.21.0")
	if said, ok := move(`"what":"Wide","frames":3`); ok || !strings.Contains(said, "hasn't synced") {
		t.Error("nothing to move yet:", said)
	}
	write(t, filepath.Join(dir, "Misc", "AnySync", "sync.json"), `{}`)
	for _, wrong := range []string{`"what":"Wide"`, `"what":" ","frames":3`, `"what":"Wide","frames":3,"seconds":1`} {
		if said, ok := move(wrong); ok {
			t.Error(wrong, said)
		}
	}
	if len(ran) != 0 {
		t.Fatal(ran)
	}
	for _, c := range [][2]string{{`"what":"Wide","frames":3`, "Wide=3f"}, {`"what":"C0001.MP4","seconds":-0.5`, "C0001.MP4=-0.5"}} {
		if said, ok := move(c[0]); !ok || ran[len(ran)-1] != "--sync "+dir+" --move "+c[1] || !strings.Contains(said, `"moved":true`) {
			t.Error("one after the other:", said, ran)
		}
	}
	answer = `{"result":"stopped","notes":["Nothing here is called Drone. The tracks are Wide, Close."]}`
	if said, ok := move(`"what":"Drone","frames":3`); ok || !strings.Contains(said, "The tracks are Wide") {
		t.Error("AnySync's own words:", said)
	}
	// While AnySync is syncing it, a move would be lost.
	past := time.Now().Add(-time.Minute)
	os.Chtimes(filepath.Join(dir, "Misc", "AnySync", "sync.json"), past, past)
	if said, ok := use(t, h, key, "sync_shoot", `{"shoot":"`+shoot+`","again":true}`); !ok || len(d.started) != 1 {
		t.Fatal(said)
	}
	if said, ok := move(`"what":"Wide","frames":3`); ok || !strings.Contains(said, "still working") {
		t.Error("in the middle of a sync:", said)
	}
	if said, ok := use(t, h, connectAI(t, h, connect.Look), "adjust_sync", `{"shoot":"`+shoot+`","what":"Wide","frames":3}`); ok {
		t.Error("only looking", said)
	}
}

func TestWhichVersionIsOlder(t *testing.T) {
	for v, want := range map[string]bool{"0.20.9": true, "0.21.0": false, "0.21.1": false, "0.3.0": true, "1.0.0": false, "": true, "0.21": true, "x.1.2": true} {
		if older(v, "0.21.0") != want {
			t.Error(v)
		}
	}
}
