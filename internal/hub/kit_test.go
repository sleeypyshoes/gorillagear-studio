package hub

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/kit"
)

// The tests' own program is the runner, as the hub's is.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == kit.Option {
		kit.Run(os.Stdin, os.Stdout)
		return
	}
	os.Exit(m.Run())
}

func TestTryingThePretendSlider(t *testing.T) {
	h, _ := newHub(t, "windows")
	defer h.Close()
	if _, text := ask(h, here, "GET", "/api/plugins", ""); !strings.Contains(text, `"name":"Pretend slider"`) || !strings.Contains(text, `"id":"gorillagear.pretend-gimbal"`) {
		t.Error(text)
	}
	code, text := ask(h, here, "POST", "/api/build/example", `{"id":"gorillagear.pretend-slider"}`)
	var got tried
	if json.Unmarshal([]byte(text), &got); code != 200 || got.Kit == nil || got.Kit.Status != "ready" || len(got.Kit.Axes) != 1 {
		t.Fatal(code, text)
	}
	path := "/api/try/" + got.Try + "/kit"
	if code, _ := ask(h, here, "POST", "/api/build/example", `{"id":"mine.other"}`); code != 404 {
		t.Error("there is an example that isn't there")
	}
	if code, text := ask(h, here, "POST", path, `{"do":"move","with":{"to":{"slide":35},"seconds":0.1}}`); code != 200 {
		t.Error(code, text)
	}
	time.Sleep(400 * time.Millisecond)
	if _, text := ask(h, here, "GET", path, ""); !strings.Contains(text, `"slide":35`) {
		t.Error(text)
	}
	if code, _ := ask(h, here, "POST", path, `{"do":"record","with":{"on":true}}`); code == 200 {
		t.Error("a slider recorded")
	}
	if code, text := ask(h, here, "POST", "/api/build/add", `{"try":"`+got.Try+`"}`); code != 200 {
		t.Fatal(text)
	}
	if h.session != nil {
		t.Error("it still runs after it was added")
	}
	if _, text := ask(h, here, "GET", "/api/plugins", ""); strings.Contains(text, `{"id":"gorillagear.pretend-slider"`) || !strings.Contains(text, `{"id":"gorillagear.pretend-gimbal"`) {
		t.Error(text)
	}
	if code, _ := ask(h, here, "GET", path, ""); code != 409 {
		t.Error(code)
	}
}

// The plug-ins for real devices have to work in the try-out, where nothing is connected.
func TestTryingTheOnesForRealDevices(t *testing.T) {
	for _, id := range []string{"gorillagear.dji-rs", "gorillagear.shark-nano"} {
		t.Run(id, func(t *testing.T) { tryPan(t, id) })
	}
}

func tryPan(t *testing.T, id string) {
	h, _ := newHub(t, "windows")
	defer h.Close()
	code, text := ask(h, here, "POST", "/api/build/example", `{"id":"`+id+`"}`)
	var got tried
	if json.Unmarshal([]byte(text), &got); code != 200 || got.Kit == nil || got.Kit.Status != "ready" || len(got.Kit.Axes) != 2 {
		t.Fatal(code, text)
	}
	path := "/api/try/" + got.Try + "/kit"
	if code, text := ask(h, here, "POST", path, `{"do":"move","with":{"to":{"pan":3},"seconds":0.5}}`); code != 200 {
		t.Fatal(code, text)
	}
	for range 40 {
		time.Sleep(100 * time.Millisecond)
		if _, text = ask(h, here, "GET", path, ""); strings.Contains(text, `"pan":3`) || strings.Contains(text, `"pan":2.9`) {
			return
		}
	}
	t.Error("it didn't arrive", text)
}

func TestKitThatWontStartSaysWhy(t *testing.T) {
	h, _ := newHub(t, "linux")
	defer h.Close()
	send, _ := json.Marshal(map[string]string{"app": "multicam", "answer": "/* suite-app\n{\"suite\":1,\"id\":\"mine.x\",\"name\":\"X\",\"kind\":\"plugin\",\"type\":\"kit\",\"version\":\"1.0.0\",\"for\":[\"multicam\"],\"kit\":{\"device\":\"other\",\"connect\":{\"how\":\"none\"}}}\n*/\nkit({connect() { throw new Error('no luck'); }});"})
	if _, text := ask(h, here, "POST", "/api/build/check", string(send)); !strings.Contains(text, "no luck") || !strings.Contains(text, `"fix"`) {
		t.Error(text)
	}
	phoneHub, _ := newHub(t, "android")
	if _, text := ask(phoneHub, here, "GET", "/api/plugins", ""); !strings.Contains(text, `"examples":[]`) {
		t.Error("offered where it can't run")
	}
}
