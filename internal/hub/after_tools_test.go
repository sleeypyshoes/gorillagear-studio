package hub

import (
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
}
