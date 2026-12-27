package hub

import (
	"encoding/json"
	"strings"
	"testing"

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
