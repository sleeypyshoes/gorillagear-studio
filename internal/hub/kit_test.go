package hub

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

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
	if _, text := ask(h, here, "GET", "/api/plugins", ""); !strings.Contains(text, `"example":"Pretend slider"`) {
		t.Error(text)
	}
	code, text := ask(h, here, "POST", "/api/build/example", `{}`)
	var got tried
	if json.Unmarshal([]byte(text), &got); code != 200 || got.Kit == nil || got.Kit.Status != "ready" || len(got.Kit.Controls) < 5 {
		t.Fatal(code, text)
	}
	path := "/api/try/" + got.Try + "/kit"
	if code, text := ask(h, here, "POST", path, `{"do":"set","with":{"key":"speed","value":35}}`); code != 200 {
		t.Error(code, text)
	}
	if _, text := ask(h, here, "GET", path, ""); !strings.Contains(text, `"speed":35`) {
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
	if _, text := ask(h, here, "GET", "/api/plugins", ""); !strings.Contains(text, `"example":""`) || !strings.Contains(text, "gorillagear.pretend-slider") {
		t.Error(text)
	}
	if code, _ := ask(h, here, "GET", path, ""); code != 409 {
		t.Error(code)
	}
}

func TestKitThatWontStartSaysWhy(t *testing.T) {
	h, _ := newHub(t, "linux")
	defer h.Close()
	send, _ := json.Marshal(map[string]string{"app": "multicam", "answer": "/* suite-app\n{\"suite\":1,\"id\":\"mine.x\",\"name\":\"X\",\"kind\":\"plugin\",\"type\":\"kit\",\"version\":\"1.0.0\",\"for\":[\"multicam\"],\"kit\":{\"device\":\"other\",\"connect\":{\"how\":\"none\"}}}\n*/\nkit({connect() { throw new Error('no luck'); }});"})
	if _, text := ask(h, here, "POST", "/api/build/check", string(send)); !strings.Contains(text, "no luck") || !strings.Contains(text, `"fix"`) {
		t.Error(text)
	}
	phoneHub, _ := newHub(t, "android")
	if _, text := ask(phoneHub, here, "GET", "/api/plugins", ""); !strings.Contains(text, `"example":""`) {
		t.Error("offered where it can't run")
	}
}
