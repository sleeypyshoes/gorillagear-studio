package hub

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

type roomsSeen struct {
	Now     *keptRoom
	Setups  []keptRoom
	Damaged int
	At      int64
}

func askRooms(t *testing.T, h *Hub, from, method, path, body string, want int) (r roomsSeen) {
	t.Helper()
	code, text := ask(h, from, method, "/api/rooms"+path, body)
	if code != want {
		t.Fatalf("%s %s: %d %s", method, path, code, text)
	}
	if json.Unmarshal([]byte(text), &r) != nil {
		t.Fatal(text)
	}
	return r
}

func TestRoomsAreTheSameOnEveryDevice(t *testing.T) {
	h, _ := newHub(t, suite.Pi) // which is open to other devices from the start
	if r := askRooms(t, h, here, "GET", "", "", 200); r.Now != nil || r.Setups == nil || len(r.Setups) != 0 {
		t.Fatal(r)
	}
	askRooms(t, h, here, "POST", "/setups/s2", `{"name":"  Podcast   for two ","room":{"pieces":[{"kind":"sofa"}],"room":{"w":4}}}`, 200)
	askRooms(t, h, here, "POST", "/setups/s1", `{"name":"Interview","room":{"pieces":[]}}`, 200)
	r := askRooms(t, h, phone, "GET", "", "", 200)
	if len(r.Setups) != 2 || r.Setups[0].Name != "Interview" || r.Setups[1].Name != "Podcast for two" || r.Setups[1].ID != "s2" || !strings.Contains(string(r.Setups[1].Room), `"sofa"`) {
		t.Fatalf("%+v", r.Setups)
	}
	// Deleted on one device, it is gone from both, and its file is put aside
	askRooms(t, h, phone, "POST", "/setups/s2/remove", `{}`, 200)
	askRooms(t, h, here, "POST", "/setups/s2/remove", `{}`, 200)
	if r := askRooms(t, h, here, "GET", "", "", 200); len(r.Setups) != 1 {
		t.Error(r.Setups)
	}
	if _, err := os.Stat(h.roomFile("deleted/setup-s2")); err != nil {
		t.Error(err)
	}
}

func TestTheOpenRoomIsNeverSavedOver(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	save := func(page, room string, was int64, want int) int64 {
		t.Helper()
		return askRooms(t, h, here, "POST", "/now", fmt.Sprintf(`{"page":%q,"was":%d,"room":{"pieces":[%q]}}`, page, was, room), want).At
	}
	first := save("laptop", "one", 0, 200)
	second := save("laptop", "two", first, 200)
	if second <= first {
		t.Fatal(first, second)
	}
	third := save("laptop", "three", first, 200) // its own answer got lost on the way
	save("ipad", "other", second, 409)
	save("ipad", "other", 0, 409)
	if r := askRooms(t, h, here, "GET", "", "", 200); !strings.Contains(string(r.Now.Room), "three") {
		t.Error(string(r.Now.Room))
	}
	save("ipad", "other", third, 200) // it has seen that one
	save("laptop", "four", third, 409)
}

func TestWhatIsNoRoomIsRefused(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	for path, body := range map[string]string{
		"/now":        `{"room":{"w":4}}`,
		"/setups/a":   `{"name":"","room":{"pieces":[]}}`,
		"/setups/b":   `{"name":"` + strings.Repeat("é", 41) + `","room":{"pieces":[]}}`,
		"/setups/c":   `{"name":"No room"}`,
		"/setups/A-1": `{"name":"Its name is a path","room":{"pieces":[]}}`,
		"/setups/d":   `{"name":"Huge","room":{"pieces":["` + strings.Repeat("x", mostRoom) + `"]}}`,
	} {
		askRooms(t, h, here, "POST", path, body, 400)
	}
	askRooms(t, h, here, "POST", "/setups/..%2Fnow/remove", `{}`, 400)
	// A damaged set-up is left out and counted. A damaged open room says so, and isn't saved over.
	write(t, h.roomFile("setup-x"), `{"version":1,`)
	if r := askRooms(t, h, here, "GET", "", "", 200); r.Damaged != 1 || len(r.Setups) != 0 {
		t.Error(r)
	}
	write(t, h.roomFile("now"), `{`)
	askRooms(t, h, here, "GET", "", "", 500)
	askRooms(t, h, here, "POST", "/now", `{"room":{"pieces":[]}}`, 500)
}
