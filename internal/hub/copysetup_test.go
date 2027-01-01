package hub

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/ai"
	"github.com/sleeypyshoes/gorillagear-studio/internal/behave"
	"github.com/sleeypyshoes/gorillagear-studio/internal/plugins"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// pretendPrompter is as much of PiPrompter as a copy needs.
type pretendPrompter struct {
	mu       sync.Mutex
	after    string
	accounts map[string]json.RawMessage
}

func (p *pretendPrompter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch r.Method + " " + r.URL.Path {
	case "GET /api/ping":
		io.WriteString(w, `{"id":"piprompter","version":"0.45.0","busy":[]}`)
	case "POST /copy-setup/give":
		var ask struct{ Accounts bool }
		json.NewDecoder(r.Body).Decode(&ask)
		said := prompterSetup{Version: 1, After: json.RawMessage(p.after)}
		if ask.Accounts {
			said.Accounts = p.accounts
		}
		json.NewEncoder(w).Encode(said)
	case "POST /copy-setup/take":
		var said prompterSetup
		json.NewDecoder(r.Body).Decode(&said)
		if !isNone(said.After) {
			p.after = string(said.After)
		}
		for name, v := range said.Accounts {
			if isNone(v) {
				delete(p.accounts, name)
			} else {
				p.accounts[name] = v
			}
		}
		io.WriteString(w, `{}`)
	default:
		w.WriteHeader(404)
	}
}

func (p *pretendPrompter) account(name string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return string(p.accounts[name])
}

func prompterOn(t *testing.T, h *Hub, to string) *pretendPrompter {
	p := &pretendPrompter{after: `{"delivery":{"destination":"` + to + `"}}`, accounts: map[string]json.RawMessage{}}
	s := httptest.NewServer(p)
	t.Cleanup(s.Close)
	_, port, _ := net.SplitHostPort(s.Listener.Addr().String())
	write(t, filepath.Join(h.Dir, "apps", "piprompter.json"), `{"id":"piprompter","name":"PiPrompter","kind":"app","launch":[],"serves":{"port":`+port+`,"page":"/"}}`)
	h.forgetApps()
	return p
}

const driveKey, claudeKey = "refresh-drive-secret", "sk-ant-prompter-secret"

type copyPair struct {
	pc, pi           *Hub
	onPC, onPi       *pretendCameras
	pcPrompt, piTold *pretendPrompter
}

func copyingPair(t *testing.T) copyPair {
	t.Helper()
	was := copyEvery
	copyEvery = 10 * time.Millisecond
	t.Cleanup(func() { copyEvery = was })
	pc, pi, onPC, onPi := linkedPair(t)
	c := copyPair{pc, pi, onPC, onPi, prompterOn(t, pc, "none"), prompterOn(t, pi, "drive")}
	c.piTold.accounts["drive"] = json.RawMessage(`{"id":"x","refresh":"` + driveKey + `"}`)
	c.piTold.accounts["claude"] = json.RawMessage(`{"key":"` + claudeKey + `"}`)
	if err := pi.aiStore().Save(ai.Provider{ID: "gemini", Type: ai.Gemini, Name: "Gemini", Fast: "f", Best: "b"}, "gemini-secret"); err != nil {
		t.Fatal(err)
	}
	pi.aiStore().Save(ai.Provider{ID: "local", Type: ai.Compatible, Name: "On the Pi", URL: "http://127.0.0.1:11434/v1"}, "")
	pi.aiStore().SetDefault("gemini")
	pi.aiStore().SetFeature("titles", "local")
	pi.aiStore().SetKey("auphonic", "auphonic-secret")
	return c
}

func say(t *testing.T, h *Hub, path, send string, want int) string {
	t.Helper()
	code, text := ask(h, here, "POST", path, send)
	if code != want {
		t.Fatalf("%s: got %d, want %d: %s", path, code, want, text)
	}
	return text
}

func copyNow(t *testing.T, h *Hub) copyState {
	t.Helper()
	code, text := ask(h, here, "GET", "/api/copy", "")
	if code != 200 {
		t.Fatal(code, text)
	}
	var st copyState
	json.Unmarshal([]byte(text), &st)
	return st
}

func askFrom(t *testing.T, to, from *Hub, groups string, keep bool) copyAsk {
	t.Helper()
	say(t, to, "/api/copy/start", fmt.Sprintf(`{"machine":"other","groups":%s,"keep":%v}`, groups, keep), 200)
	eventually(t, "the question", func() bool { return len(from.copying.waiting()) == 1 && copyNow(t, to).Get.State == "number" })
	return from.copying.waiting()[0]
}

func finished(t *testing.T, h *Hub) *getting {
	t.Helper()
	eventually(t, "the copy to end", func() bool { s := copyNow(t, h).Get.State; return s == "done" || s == "failed" })
	return copyNow(t, h).Get
}

const everyGroup = `["cameras","after","accounts","plugins","rooms"]`

func TestASetUpIsCopied(t *testing.T) {
	c := copyingPair(t)
	if err := c.pi.store().Save(plugins.Draft{Plugin: plugins.Plugin{Suite: 1, ID: "mine.notes", Name: "Notes", Version: "1", Kind: "plugin", Type: "panel", By: "me", For: []string{"piprompter"}}, HTML: "<p>notes</p>"}); err != nil {
		t.Log("the plug-in isn't valid here:", err)
	}
	a := askFrom(t, c.pc, c.pi, everyGroup, false)
	g := copyNow(t, c.pc).Get
	if !regexp.MustCompile(`^\d{3} \d{3}$`).MatchString(g.Number) || g.Number != a.Number {
		t.Fatalf("the screens show %q and %q", g.Number, a.Number)
	}
	if want := []string{"Auphonic", "Claude", "Gemini", "Google Drive", "On the Pi"}; !slices.Equal(slices.Sorted(slices.Values(a.Accounts)), want[:4]) {
		t.Error("what it says would go:", a.Accounts)
	}
	if c.pcPrompt.account("drive") != "" || c.onPC.has("Pi cam") {
		t.Fatal("something went before the yes")
	}
	say(t, c.pi, "/api/copy/allow", `{"id":"`+a.ID+`","yes":true,"keys":true}`, 200)
	if g = finished(t, c.pc); g.State != "done" {
		t.Fatal(g.Error)
	}
	if !strings.Contains(c.pcPrompt.account("drive"), driveKey) || !strings.Contains(c.pcPrompt.account("claude"), claudeKey) || !strings.Contains(c.pcPrompt.after, "drive") {
		t.Error("the prompter's:", c.pcPrompt.accounts, c.pcPrompt.after)
	}
	if !c.onPC.has("PC cam", "Pi cam") {
		t.Error("cameras:", c.onPC.things)
	}
	s := c.pc.aiStore()
	now, _ := s.Settings()
	if k, _ := s.Key("gemini"); k != "gemini-secret" || now.Default != "gemini" || len(now.Providers) != 1 || len(now.Features) != 0 {
		t.Errorf("the AIs: %+v", now)
	}
	if k, _ := s.Key("auphonic"); k != "auphonic-secret" {
		t.Error("the sound service:", k)
	}
	if g.Got.Using != c.pi.Machine {
		t.Errorf("who uses the cameras: %+v", g.Got)
	}
	// Nothing that a page is sent has a key in it
	_, page := ask(c.pc, here, "GET", "/api/copy", "")
	for _, secret := range []string{driveKey, claudeKey, "gemini-secret", "auphonic-secret", "light-key"} {
		if strings.Contains(page, secret) {
			t.Error("the page is sent", secret)
		}
	}
	for _, name := range []string{beforeFile} {
		if i, err := os.Stat(filepath.Join(c.pc.Dir, name)); err != nil || i.Mode().Perm()&0o077 != 0 {
			t.Error(name, i.Mode(), err)
		}
	}
}

func TestNothingIsCopiedWithoutAYes(t *testing.T) {
	c := copyingPair(t)
	a := askFrom(t, c.pc, c.pi, everyGroup, true)
	// The machine that asks can't say yes for the other, though it is signed in there.
	if code, _ := ask(c.pi, a.askedFrom(c.pi), "POST", "/api/copy/allow", `{"id":"`+a.ID+`","yes":true,"keys":true}`); code == 200 {
		t.Error("it allowed itself")
	}
	if code, text := ask(c.pi, phone, "POST", "/api/copy/look", `{"id":"`+a.ID+`"}`); strings.Contains(text, "sealed") {
		t.Error("given before the yes:", code, text)
	}
	say(t, c.pi, "/api/copy/allow", `{"id":"`+a.ID+`","yes":false}`, 200)
	if g := finished(t, c.pc); g.State != "failed" || !strings.Contains(g.Error, "Not now") {
		t.Error(g)
	}
	if len(c.pcPrompt.accounts) != 0 || c.onPC.has("Pi cam") || len(c.pc.copiesNow().Peers)+len(c.pi.copiesNow().Peers) != 0 {
		t.Error("something was copied")
	}
}

func (a copyAsk) askedFrom(h *Hub) string {
	h.copying.mu.Lock()
	defer h.copying.mu.Unlock()
	for _, x := range h.copying.asks {
		if x.ID == a.ID && x.from != "127.0.0.1" {
			return x.from + ":5000"
		}
	}
	// Both are on one computer in a test, so it is given an address of its own.
	for _, x := range h.copying.asks {
		x.from = "192.168.1.9"
	}
	return phone
}

func TestAllowedWithoutTheKeys(t *testing.T) {
	c := copyingPair(t)
	a := askFrom(t, c.pc, c.pi, everyGroup, false)
	say(t, c.pi, "/api/copy/allow", `{"id":"`+a.ID+`","yes":true,"keys":false}`, 200)
	g := finished(t, c.pc)
	if g.State != "done" || g.Got.Accounts || len(c.pcPrompt.accounts) != 0 || c.pc.aiStore().HasKey("gemini") {
		t.Fatal(g, c.pcPrompt.accounts)
	}
	if !strings.Contains(c.pcPrompt.after, "drive") {
		t.Error("After filming didn't come:", c.pcPrompt.after)
	}
}

// Somebody in between has keys of their own. They can't show a key other than the one they promised.
func TestAKeyThatWasntPromisedIsRefused(t *testing.T) {
	c := copyingPair(t)
	promised := promise(make([]byte, 32), make([]byte, 32))
	send, _ := json.Marshal(copyHello{"PC", suite.Windows, promised, []string{"accounts"}, false, false})
	var k copyKey
	json.Unmarshal([]byte(say(t, c.pi, "/api/copy/ask", string(send), 200)), &k)
	other, _ := json.Marshal(copyKey{k.ID, c.pc.setup.key.PublicKey().Bytes(), make([]byte, 32)})
	say(t, c.pi, "/api/copy/show", string(other), 400)
	if len(c.pi.copying.waiting()) != 0 {
		t.Error("it still asks")
	}
	a, b := numberOf([]byte("a"), []byte("b"), []byte("s")), numberOf([]byte("a"), []byte("c"), []byte("s"))
	if a == b {
		t.Error("another key gives the same number")
	}
}

func TestPutBackAsItWas(t *testing.T) {
	c := copyingPair(t)
	c.pcPrompt.accounts["claude"] = json.RawMessage(`{"key":"sk-ant-of-the-pc"}`)
	c.pc.aiStore().SetKey("auphonic", "of-the-pc")
	a := askFrom(t, c.pc, c.pi, everyGroup, true)
	say(t, c.pi, "/api/copy/allow", `{"id":"`+a.ID+`","yes":true,"keys":true}`, 200)
	if g := finished(t, c.pc); g.State != "done" || copyNow(t, c.pc).Back == "" || len(copyNow(t, c.pc).Kept) != 1 {
		t.Fatal(g)
	}
	say(t, c.pc, "/api/copy/back", `{}`, 200)
	if c.pcPrompt.account("claude") != `{"key":"sk-ant-of-the-pc"}` || c.pcPrompt.account("drive") != "" || !strings.Contains(c.pcPrompt.after, "none") {
		t.Error("the prompter's:", c.pcPrompt.accounts, c.pcPrompt.after)
	}
	if k, _ := c.pc.aiStore().Key("auphonic"); k != "of-the-pc" || c.pc.aiStore().HasKey("gemini") {
		t.Error("the AIs'")
	}
	if !c.onPC.back {
		t.Error("the cameras weren't put back")
	}
	if st := copyNow(t, c.pc); st.Back != "" || len(st.Kept) != 0 {
		t.Error(st)
	}
}

func kept(t *testing.T, c copyPair) copyPeer {
	t.Helper()
	a := askFrom(t, c.pc, c.pi, everyGroup, true)
	say(t, c.pi, "/api/copy/allow", `{"id":"`+a.ID+`","yes":true,"keys":true}`, 200)
	if g := finished(t, c.pc); g.State != "done" {
		t.Fatal(g.Error)
	}
	eventually(t, "both to keep it", func() bool { return len(c.pc.copiesNow().Peers) == 1 && len(c.pi.copiesNow().Peers) == 1 })
	return c.pc.copiesNow().Peers[0]
}

func TestKeptTheSame(t *testing.T) {
	c := copyingPair(t)
	p := kept(t, c)
	look := func() {
		t.Helper()
		c.pc.lookSame(p)
		if e := c.pc.copiesNow().Peers[0].Error; e != "" {
			t.Fatal(e)
		}
	}
	look()
	marks := c.pc.copiesNow().Marks
	look()
	if again := c.pc.copiesNow().Marks; fmt.Sprint(again) != fmt.Sprint(marks) {
		t.Error("something goes to and fro:", marks, again)
	}
	// Changed there, it comes here
	c.pi.aiStore().SetKey("auphonic", "changed-on-the-pi")
	c.piTold.mu.Lock()
	c.piTold.after = `{"delivery":{"destination":"drive","folder":"New"}}`
	c.piTold.mu.Unlock()
	look()
	if k, _ := c.pc.aiStore().Key("auphonic"); k != "changed-on-the-pi" || !strings.Contains(c.pcPrompt.after, "New") {
		t.Error("from the Pi:", k, c.pcPrompt.after)
	}
	// And the other way
	c.pc.aiStore().SetKey("auphonic", "changed-on-the-pc")
	look()
	if k, _ := c.pi.aiStore().Key("auphonic"); k != "changed-on-the-pc" {
		t.Error("to the Pi:", k)
	}
	// How an AI is to behave goes along, also back to how it comes
	for _, words := range []string{"Always do two takes.", ""} {
		c.pc.behaving().Change(func(r *behave.Rules) { r.Words = words })
		look()
		if r, set, _ := c.pi.behaving().Read(); r.Words != words || !set {
			t.Error("how to behave:", r, set)
		}
	}
	// Taken away here, it stays there and doesn't come back
	c.pc.aiStore().SetKey("auphonic", "")
	look()
	look()
	if c.pc.aiStore().HasKey("auphonic") || !c.pi.aiStore().HasKey("auphonic") {
		t.Error("taking a key away went over, or it came back")
	}
	// Stopped there
	say(t, c.pi, "/api/copy/unsame", `{"id":"`+p.ID+`"}`, 200)
	c.pc.lookSame(p)
	if len(c.pc.copiesNow().Peers) != 0 {
		t.Error("it goes on after it was stopped")
	}
}

func TestAStrangerCantBeKeptTheSame(t *testing.T) {
	c := copyingPair(t)
	p := kept(t, c)
	p.Key = make([]byte, 32)
	if _, err := c.pc.tellSame(t.Context(), p, sameSaid{Items: map[string]sameItem{"ai.sound.auphonic": {json.RawMessage(`{"key":"evil"}`), 1 << 60}}}); err == nil {
		t.Error("it was answered")
	}
	if k, _ := c.pi.aiStore().Key("auphonic"); k != "auphonic-secret" {
		t.Error("it was changed:", k)
	}
}

func TestAThirdDevice(t *testing.T) {
	c := copyingPair(t)
	kept(t, c)
	third, _ := newHub(t, suite.Mac)
	told := prompterOn(t, third, "none")
	if err := c.pc.Listen(0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.pc.Close)
	third.settings.Beside = []Beside{{ID: "abcd", Name: c.pc.Machine, Kind: suite.Windows, Address: fmt.Sprintf("http://127.0.0.1:%d", c.pc.Port())}}
	say(t, third, "/api/copy/start", `{"machine":"abcd","groups":["after","accounts"],"keep":true}`, 200)
	eventually(t, "the question", func() bool { return len(c.pc.copying.waiting()) == 1 })
	say(t, c.pc, "/api/copy/allow", `{"id":"`+c.pc.copying.waiting()[0].ID+`","yes":true,"keys":true}`, 200)
	if g := finished(t, third); g.State != "done" {
		t.Fatal(g.Error)
	}
	if !strings.Contains(told.account("drive"), driveKey) {
		t.Fatal("from the second to the third:", told.accounts)
	}
	// A change on the first gets to the third by way of the second
	c.pi.aiStore().SetKey("auphonic", "new-on-the-pi")
	c.pc.lookSame(c.pc.copiesNow().Peers[slices.IndexFunc(c.pc.copiesNow().Peers, func(p copyPeer) bool { return p.Machine != "" })])
	third.lookSame(third.copiesNow().Peers[0])
	if k, _ := third.aiStore().Key("auphonic"); k != "new-on-the-pi" {
		t.Error("on the third:", k)
	}
}

func TestAccountsComeOff(t *testing.T) {
	c := copyingPair(t)
	p := kept(t, c)
	say(t, c.pc, "/api/copy/off", `{"machine":"this"}`, 200)
	if len(c.pcPrompt.accounts) != 0 || c.pc.aiStore().HasKey("gemini") || c.pc.aiStore().HasKey("auphonic") {
		t.Error("left:", c.pcPrompt.accounts)
	}
	if !c.onPC.has("PC cam", "Pi cam") || !strings.Contains(c.pcPrompt.after, "drive") {
		t.Error("more than the accounts went")
	}
	files, _ := filepath.Glob(filepath.Join(c.pc.Dir, "*"))
	for _, f := range files {
		data, _ := os.ReadFile(f)
		for _, secret := range []string{driveKey, claudeKey, "gemini-secret", "auphonic-secret"} {
			if strings.Contains(string(data), secret) {
				t.Error(secret, "is still in", f)
			}
		}
	}
	if len(c.pc.copiesNow().Peers) != 0 {
		t.Error("it still follows")
	}
	c.pc.lookSame(p)
	if c.pc.aiStore().HasKey("gemini") {
		t.Error("they came back")
	}
	if code, _ := ask(c.pi, "8.8.8.8:5000", "POST", "/api/copy/off", `{"machine":"this"}`); code == 200 {
		t.Error("a stranger took them off")
	}
}

// newPair is a Pi with a PIN and a set-up, and a laptop that isn't connected to it. The Pi hears it from the network.
func newPair(t *testing.T) (c copyPair, at string) {
	t.Helper()
	c = copyingPair(t)
	c.pc.settings.Link = ""
	suite.SetPIN(c.pi.Dir, "0427")
	suite.RequirePIN(c.pi.Dir, true)
	there := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = tablet
		c.pi.server.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(there.Close)
	return c, strings.TrimPrefix(there.URL, "http://")
}

func joins(t *testing.T, h *Hub, method, send string) Asked {
	t.Helper()
	code, text := ask(h, here, method, "/api/join", send)
	if code != 200 {
		t.Fatalf("%d %s", code, text)
	}
	var a Asked
	json.Unmarshal([]byte(text), &a)
	return a
}

// One Allow connects the two and copies the set-up.
func TestConnectingCopiesTheSetUp(t *testing.T) {
	for _, keys := range []bool{true, false} {
		c, at := newPair(t)
		a := joins(t, c.pc, "POST", `{"address":"`+at+`","copy":true}`)
		if a.State != "waiting" || !a.Copies || !a.SetUp || a.Number != 0 {
			t.Fatalf("%+v", a)
		}
		if _, s := stateOf(t, c.pi, here); len(s.Asks) != 0 {
			t.Fatalf("asked twice: %+v", s.Asks)
		}
		say(t, c.pc, "/api/copy/start", `{"machine":"","keep":true}`, 200)
		eventually(t, "the question", func() bool { return len(c.pi.copying.waiting()) == 1 && copyNow(t, c.pc).Get.State == "number" })
		q := c.pi.copying.waiting()[0]
		if !q.Joins || q.Gives || q.Number != copyNow(t, c.pc).Get.Number {
			t.Fatalf("%+v", q)
		}
		if c.pc.snapshot().Link != "" || c.pcPrompt.account("drive") != "" {
			t.Fatal("something happened before the yes")
		}
		say(t, c.pi, "/api/copy/allow", fmt.Sprintf(`{"id":%q,"yes":true,"keys":%v}`, q.ID, keys), 200)
		if g := finished(t, c.pc); g.State != "done" {
			t.Fatalf("%+v", g)
		}
		if a = joins(t, c.pc, "GET", ""); c.pc.snapshot().Link != "http://"+at {
			t.Fatalf("not connected: %+v", a)
		}
		if got := strings.Contains(c.pcPrompt.account("drive"), driveKey); got != keys {
			t.Errorf("keys %v, and Drive copied: %v", keys, got)
		}
		if c.pcPrompt.after != c.piTold.after {
			t.Errorf("After filming: %s", c.pcPrompt.after)
		}
		if k := copyNow(t, c.pc); len(k.Kept) != 1 || slices.Contains(k.Kept[0].Groups, copyAccounts) != keys || k.Offer != "" {
			t.Errorf("kept the same: %+v", k)
		}
	}
}

// A new device that is asked from one that is set up is given the set-up. The keys leave once somebody said the numbers match.
func TestConnectingSetsUpTheOther(t *testing.T) {
	for _, keys := range []bool{true, false} {
		c, at := newPair(t)
		c.pcPrompt.accounts["drive"] = json.RawMessage(`{"refresh":"laptops-own"}`)
		delete(c.piTold.accounts, "drive")
		joins(t, c.pc, "POST", `{"address":"`+at+`","copy":true}`)
		say(t, c.pc, "/api/copy/start", `{"machine":"","gives":true,"keep":true}`, 200)
		eventually(t, "the question", func() bool { return len(c.pi.copying.waiting()) == 1 && copyNow(t, c.pc).Get.State == "number" })
		q := c.pi.copying.waiting()[0]
		if !q.Joins || !q.Gives {
			t.Fatalf("%+v", q)
		}
		say(t, c.pi, "/api/copy/allow", fmt.Sprintf(`{"id":%q,"yes":true,"keys":true}`, q.ID), 200)
		eventually(t, "it is let in", func() bool { return c.pc.snapshot().Link != "" })
		time.Sleep(10 * copyEvery)
		if c.piTold.account("drive") != "" {
			t.Fatal("the keys left before the numbers were said to match")
		}
		say(t, c.pc, "/api/copy/match", fmt.Sprintf(`{"keys":%v}`, keys), 200)
		if g := finished(t, c.pc); g.State != "done" {
			t.Fatalf("%+v", g)
		}
		if got := strings.Contains(c.piTold.account("drive"), "laptops-own"); got != keys {
			t.Errorf("keys %v, and Drive given: %v", keys, got)
		}
		if c.pcPrompt.account("claude") != "" {
			t.Error("the one that gives was changed too")
		}
	}
}

func TestOnlyConnecting(t *testing.T) {
	c, at := newPair(t)
	joins(t, c.pc, "POST", `{"address":"`+at+`","copy":true}`)
	say(t, c.pc, "/api/copy/notnow", `{"name":"studio-pi"}`, 200)
	a := joins(t, c.pc, "POST", `{"address":"`+at+`"}`)
	_, s := stateOf(t, c.pi, here)
	if len(s.Asks) != 1 || s.Asks[0].Number != a.Number || len(s.Copies) != 0 {
		t.Fatalf("%+v %+v", a, s.Asks)
	}
	ask(c.pi, here, "POST", "/api/ask/"+s.Asks[0].ID, `{"yes":true}`)
	if a = joins(t, c.pc, "GET", ""); a.State != "in" || a.ID != "other" {
		t.Fatalf("%+v", a)
	}
	if st := copyNow(t, c.pc); st.Offer != "" || c.pcPrompt.account("drive") != "" {
		t.Errorf("%+v", st)
	}
}

func TestConnectingWithThePINCopiesToo(t *testing.T) {
	c, at := newPair(t)
	a := joins(t, c.pc, "POST", `{"address":"`+at+`","pin":"0427","copy":true}`)
	if a.State != "in" || a.ID != "other" || !a.Copies || !a.SetUp {
		t.Fatalf("%+v", a)
	}
	if q := askFrom(t, c.pc, c.pi, everyGroup, true); q.Joins || c.pcPrompt.account("drive") != "" {
		t.Errorf("%+v", q)
	}
}

func TestRoomsGoAlong(t *testing.T) {
	c := copyingPair(t)
	room := func(h *Hub, id, name, piece string) {
		t.Helper()
		askRooms(t, h, here, "POST", "/setups/"+id, fmt.Sprintf(`{"name":%q,"room":{"pieces":[%q]}}`, name, piece), 200)
	}
	is := func(h *Hub, want string) {
		t.Helper()
		var got []string
		for _, k := range h.listedSetups().good {
			var room bytes.Buffer
			json.Compact(&room, k.Room)
			got = append(got, k.Name+" "+room.String())
		}
		if all := strings.Join(got, ", "); all != want {
			t.Errorf("%s has %s, not %s", h.Machine, all, want)
		}
	}
	room(c.pi, "s1", "Podcast", "sofa")
	room(c.pc, "s2", "Desk", "desk")
	askRooms(t, c.pi, here, "POST", "/now", `{"page":"a","room":{"pieces":["open"]}}`, 200)
	p := kept(t, c)
	if g := copyNow(t, c.pc).Get; !slices.Contains(g.Got.Did, "1 3D room from the room builder") {
		t.Error(g.Got.Did)
	}
	look := func() {
		t.Helper()
		c.pc.lookSame(c.pc.copiesNow().Peers[0])
		if e := c.pc.copiesNow().Peers[0].Error; e != "" {
			t.Fatal(e)
		}
	}
	look()
	both := `Desk {"pieces":["desk"]}, Podcast {"pieces":["sofa"]}`
	is(c.pc, both)
	is(c.pi, both)
	if now, _ := c.pc.readRoom("now"); now != nil {
		t.Error("the open room came along")
	}
	// The later change counts, whichever machine it was made on, and nothing goes to and fro
	room(c.pc, "s1", "Podcast", "armchair")
	look()
	marks := fmt.Sprint(c.pc.copiesNow().Marks)
	look()
	both = `Desk {"pieces":["desk"]}, Podcast {"pieces":["armchair"]}`
	is(c.pc, both)
	is(c.pi, both)
	if again := fmt.Sprint(c.pc.copiesNow().Marks); again != marks {
		t.Error("something goes to and fro")
	}
	// Deleted here, it stays there
	askRooms(t, c.pc, here, "POST", "/setups/s2/remove", `{}`, 200)
	look()
	look()
	is(c.pc, `Podcast {"pieces":["armchair"]}`)
	is(c.pi, both)

	// Two that were kept the same by an older Studio have their rooms the same too, once both are up to date
	for _, h := range []*Hub{c.pc, c.pi} {
		h.changeCopies(func(k *copies) { k.Peers[0].Groups = []string{copyCameras, copyAfter} })
	}
	room(c.pi, "s3", "New", "bed")
	look()
	look()
	if got := c.pi.copiesNow().Peers[0].Groups; !slices.Contains(got, copyRooms) || !slices.Contains(c.pc.copiesNow().Peers[0].Groups, copyRooms) {
		t.Error(got)
	}
	is(c.pc, `New {"pieces":["bed"]}, Podcast {"pieces":["armchair"]}`)

	// Put back, what came goes, and what was here is as it was
	p = c.pc.copiesNow().Peers[0]
	say(t, c.pc, "/api/copy/back", `{}`, 200)
	is(c.pc, `New {"pieces":["bed"]}`)
	if c.pc.lookSame(p); len(c.pc.copiesNow().Peers) != 0 {
		t.Error("still kept the same")
	}
}
