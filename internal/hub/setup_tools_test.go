package hub

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

const setups = `{"looks":[{"id":"l1","name":"Warm"}],"scenes":[{"id":"s1","name":"Desk","project":"Bikes","seconds":2,"lights":{"k":{"on":true}},"live":""}]}`

func TestAnAIChangesLooksAndScenes(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.All)
	asked := pretendApp(t, h, "multicam", map[string]string{
		"/api/removed": `{"removed":[]}`, "/api/lights": setups, "/api/scenes": setups, "/api/looks": `{"id":"l2"}`,
		"/api/looks/l1": `{"undo":"aa11"}`, "/api/scenes/s1": `{"undo":"bb22"}`, "/api/removed/bb22/restore": `{"kind":"scene","id":"s1","name":"Desk"}`,
	})
	said, ok := use(t, h, key, "delete_setup", `{"is":"scene","id":"s1"}`)
	if !ok || !strings.Contains(said, "setup|bb22") {
		t.Fatal(said)
	}
	if said, ok := use(t, h, key, "undo_delete", `{"undo":"setup|bb22"}`); !ok || !strings.Contains(said, "Desk") {
		t.Error(said)
	}
	if said, ok := use(t, h, key, "change_setup", `{"is":"look","id":"l1","save_again":true}`); !ok || !strings.Contains(said, "setup|aa11") {
		t.Error(said)
	}
	*asked = nil
	if said, ok := use(t, h, key, "change_setup", `{"is":"scene","id":"s1","name":"Table","save_again":true}`); !ok {
		t.Error(said)
	}
	var sent map[string]any
	if len(*asked) != 1 || json.Unmarshal([]byte(strings.TrimPrefix((*asked)[0], "/api/scenes ")), &sent) != nil {
		t.Fatal(*asked)
	}
	if sent["id"] != "s1" || sent["name"] != "Table" || sent["project"] != "Bikes" || sent["lights"] != true || sent["kit"] != false || sent["live"] != false {
		t.Error("saved again with what it kept before, and no more:", sent)
	}
	if said, ok := use(t, h, key, "scene_to_look", `{"scene":"s1"}`); !ok || !strings.Contains(said, "l2") {
		t.Error(said)
	}
	for tool, args := range map[string]string{"change_setup": `{"is":"look","id":"l1"}`, "delete_setup": `{"is":"look","id":"s1"}`, "scene_to_look": `{"scene":"l1"}`} {
		if said, ok := use(t, h, key, tool, args); ok {
			t.Error(tool, said)
		}
	}
}

func TestAnOlderMulticamDeletesNothing(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.All)
	pretendApp(t, h, "multicam", map[string]string{"/api/lights": setups, "/api/scenes": setups, "/api/looks/l1": `{}`})
	if said, ok := use(t, h, key, "delete_setup", `{"is":"look","id":"l1"}`); ok || !strings.Contains(said, "0.36.0") {
		t.Error("it wouldn't keep a copy:", said)
	}
}

func TestDeletingASceneCanWaitForAYes(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	pretendApp(t, h, "multicam", map[string]string{"/api/removed": `{}`, "/api/scenes": setups, "/api/scenes/s1": `{"undo":"bb22"}`})
	if said, ok := use(t, h, key, "delete_setup", `{"is":"scene","id":"s1"}`); !ok || !strings.Contains(said, "waiting") {
		t.Error(said)
	}
}

func TestArchivingAScene(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	answers := map[string]string{"/api/removed": `{"removed":[{"id":"cc33","kind":"look","name":"Cold","project":"Bikes","state":"archived","at":5}]}`, "/api/scenes/s1": `{"undo":"bb22"}`,
		"/api/removed/bb22/state": `{}`, "/api/removed/cc33/state": `{}`, "/api/removed/bb22/restore": `{}`}
	asked := pretendApp(t, h, "multicam", answers)
	if said, ok := use(t, h, key, "archive", `{"kind":"scene","id":"s1"}`); !ok || !strings.Contains(said, "bin|multicam|scene|bb22") || last(asked) != `/api/removed/bb22/state {"state":"archived"}` {
		t.Error(said, *asked)
	}
	if h.has(t, "cc33") != "archived" {
		t.Error("it is in the Archive")
	}
	does(t, h, "/api/bin", `{"do":"delete","kind":"look","app":"multicam","id":"cc33"}`, 200)
	if last(asked) != `/api/removed/cc33/state {"state":"deleted"}` {
		t.Error("from the Archive to the bin:", *asked)
	}
	delete(answers, "/api/removed/bb22/state") // one that has no Archive yet: the scene is as it was
	if said, ok := use(t, h, key, "archive", `{"kind":"scene","id":"s1"}`); ok || last(asked) != "/api/removed/bb22/restore {}" {
		t.Error(said, *asked)
	}
}
