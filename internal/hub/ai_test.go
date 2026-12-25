package hub

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

const page = `<!doctype html><html><head><script type="application/json" id="suite-app">{"suite":1,"id":"mine.clock","name":"Clock","kind":"plugin","type":"page","version":"1.0.0","for":["multicam"],"uses":{}}</script></head><body%s>12:00</body></html>`

// model pretends to be a local AI giving these replies in turn.
func model(t *testing.T, replies ...string) (address string, asked *[]string) {
	asked = &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			io.WriteString(w, `{"data":[{"id":"big"},{"id":"small"}]}`)
			return
		}
		b, _ := io.ReadAll(r.Body)
		*asked = append(*asked, string(b))
		line, _ := json.Marshal(replies[min(len(*asked), len(replies))-1])
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%s},\"finish_reason\":\"stop\"}]}\n\n", line)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, asked
}

func addLocal(t *testing.T, h *Hub, address string) {
	t.Helper()
	if code, text := ask(h, here, "POST", "/api/ai/providers", `{"kind":"local","url":"`+address+`","key":"secret-key"}`); code != 200 {
		t.Fatal(code, text)
	}
	if code, text := ask(h, here, "POST", "/api/ai/default", `{"id":"local-model","everything":true}`); code != 200 {
		t.Fatal(code, text)
	}
}

func TestAddingAnAI(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	write(t, filepath.Join(h.Dir, "apps", "piprompter.json"), `{"suite":1,"id":"piprompter","name":"PiPrompter","kind":"app","version":"1","launch":[],"features":[{"id":"tidy","name":"Tidy reads","default":false,"ai":"best","sends":"Your script"}]}`)
	suite.RequirePIN(h.Dir, false)
	address, _ := model(t, "")
	if code, _ := ask(h, phone, "POST", "/api/ai/providers", `{"kind":"local","url":"`+address+`"}`); code != 403 {
		t.Error("another device added one", code)
	}
	if code, _ := ask(h, here, "POST", "/api/ai/providers", `{"kind":"local","url":"http://example.com"}`); code != 400 {
		t.Error("took an open address on the internet", code)
	}
	addLocal(t, h, address)
	for _, from := range []string{here, phone} {
		if _, text := ask(h, from, "GET", "/api/ai", ""); strings.Contains(text, "secret-key") || !strings.Contains(text, `"key":true`) {
			t.Error("the page was told the wrong thing", text)
		}
	}
	if !h.store().Feature("piprompter", "tidy", false) {
		t.Error("everything didn't switch the feature on")
	}
	if _, text := ask(h, here, "GET", "/api/plugins", ""); strings.Contains(text, "Tidy reads") {
		t.Error("listed in two places")
	}
	// The old key must not follow the name to a new address.
	second, _ := model(t, "")
	if code, _ := ask(h, here, "POST", "/api/ai/providers", `{"kind":"local","url":"`+second+`"}`); code != 409 {
		t.Error("got", code)
	}
	if code, _ := ask(h, here, "POST", "/api/ai/features/piprompter.tidy", `{"uses":"nobody"}`); code != 400 {
		t.Error("got", code)
	}
	ask(h, here, "POST", "/api/ai/providers/local-model/remove", `{}`)
	if kept, _ := os.ReadFile(filepath.Join(h.Dir, "ai-keys.json")); strings.Contains(string(kept), "secret-key") {
		t.Error("the key is still there")
	}
}

func TestMakingAPluginWithIt(t *testing.T) {
	good, bad := fmt.Sprintf(page, ""), fmt.Sprintf(page, ` onclick="x()"`)
	for name, c := range map[string]struct {
		replies []string
		asked   int
		want    string
	}{
		"first time":  {[]string{good}, 1, `"try":`},
		"second time": {[]string{bad, good}, 2, `"try":`},
		"never":       {[]string{bad}, 2, `"problem":`},
		"can't":       {[]string{"That needs the internet."}, 1, `"said":"That needs`},
	} {
		h, _ := newHub(t, suite.Windows)
		address, asked := model(t, c.replies...)
		if code, _ := ask(h, here, "POST", "/api/build/make", `{"app":"multicam","want":"a clock"}`); code != 409 {
			t.Error("made one with no AI", code)
		}
		addLocal(t, h, address)
		code, text := ask(h, here, "POST", "/api/build/make", `{"app":"multicam","want":"a clock"}`)
		if code != 200 || !strings.Contains(text, c.want) || len(*asked) != c.asked {
			t.Errorf("%s: %d %s after %d", name, code, text, len(*asked))
		}
		if strings.Contains(strings.Join(*asked, ""), h.Dir) {
			t.Errorf("%s: sent something about this machine", name)
		}
	}
}

func TestOnlySignedInDevicesSpend(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	address, asked := model(t, fmt.Sprintf(page, ""))
	addLocal(t, h, address)
	suite.RequirePIN(h.Dir, false)
	if code, _ := ask(h, phone, "POST", "/api/build/make", `{"app":"multicam","want":"a clock"}`); code != 403 || len(*asked) != 0 {
		t.Error("spent someone else's money", code)
	}
	suite.SetPIN(h.Dir, "0427")
	suite.RequirePIN(h.Dir, true)
	token, _ := suite.AddDevice(h.Dir, "Phone")
	if code, text := ask(h, phone, "POST", "/api/build/make", `{"app":"multicam","want":"a clock"}`, "Cookie", suite.CookieName+"="+token); code != 200 {
		t.Error("got", code, text)
	}
}

func TestAPluginSavedByAnAgent(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	if _, text := ask(h, here, "POST", "/api/build/brief", `{"app":"multicam","want":"a clock","files":true}`); !strings.Contains(text, filepath.ToSlash(h.Dir)) && !strings.Contains(text, "suite-app.json`") {
		t.Error("the brief doesn't say where", text)
	}
	dir := filepath.Join(h.Dir, "plugins", "mine.clock")
	list := func() string { _, text := ask(h, here, "GET", "/api/plugins", ""); return text }
	write(t, filepath.Join(dir, "index.html"), fmt.Sprintf(page, ""))
	if got := list(); !strings.Contains(got, "suite-app.json is missing") || !strings.Contains(got, `"fix":"`) {
		t.Error("got", got)
	}
	write(t, filepath.Join(dir, "suite-app.json"), `{"suite":1,"id":"mine.clock","name":"Clock","kind":"plugin","type":"page","version":"1.0.0","for":["multicam"],"uses":{}}`)
	if got := list(); !strings.Contains(got, `"on":false`) || strings.Contains(got, "refused") {
		t.Error("got", got)
	}
	if code, text := ask(h, here, "POST", "/api/plugins/mine.clock/try", `{}`); code != 200 || !strings.Contains(text, `"try":`) {
		t.Error("got", code, text)
	}
	write(t, filepath.Join(dir, "index.html"), fmt.Sprintf(page, ` onclick="x()"`))
	if code, _ := ask(h, here, "POST", "/api/plugins/mine.clock/switch", `{"on":true}`); code == 200 {
		t.Error("switched on one that won't work")
	}
}

func TestSoundServices(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	write(t, filepath.Join(h.Dir, "apps", "piprompter.json"), `{"suite":1,"id":"piprompter","name":"PiPrompter","kind":"app","version":"1","launch":[],"features":[{"id":"tidy-freestyle","name":"Tidy","default":false,"ai":"best","needs":["assemblyai"]}]}`)
	state := func() string { _, text := ask(h, here, "GET", "/api/ai", ""); return text }
	if got := state(); !strings.Contains(got, `"missing":["AssemblyAI"]`) {
		t.Error("got", got)
	}
	if code, _ := ask(h, here, "POST", "/api/ai/sound/assemblyai", `{"key":"k-secret"}`); code != 400 || h.aiStore().HasKey("assemblyai") {
		t.Error("saved without a region", code)
	}
	ask(h, here, "POST", "/api/ai/sound/assemblyai", `{"key":"k-secret","region":"eu"}`)
	ask(h, here, "POST", "/api/ai/sound/auphonic", `{"key":"k-secret"}`)
	if got := state(); strings.Contains(got, `"missing":["AssemblyAI"]`) || !strings.Contains(got, `"region":"eu"`) || strings.Contains(got, "k-secret") {
		t.Error("got", got)
	}
	kept, _ := os.ReadFile(filepath.Join(h.Dir, "ai.json"))
	if text := strings.Join(strings.Fields(string(kept)), ""); !strings.Contains(text, `"services":{"assemblyai":{"region":"eu"},"auphonic":{}}`) {
		t.Error("got", text)
	}
}
