package hub

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/edits"
)

func editorNow(t *testing.T, h *Hub, from string) editorState {
	t.Helper()
	code, body := ask(h, from, "GET", "/api/editor", "")
	var s editorState
	if err := json.Unmarshal([]byte(body), &s); code != http.StatusOK || err != nil {
		t.Fatal(code, body, err)
	}
	return s
}

// An edit kept by hand, with no AI and no Premiere.
func TestAnEditByHand(t *testing.T) {
	h, _ := newHub(t, "laptop")
	press := func(what object, want int) string {
		t.Helper()
		if now, ok := h.edits.Now(); ok && what["do"] != "show" {
			what["edit"] = now.ID
		}
		raw, _ := json.Marshal(what)
		code, body := ask(h, here, "POST", "/api/editor", string(raw))
		if code != want {
			t.Fatal(what, code, body)
		}
		return body
	}
	video := func(id string) *edits.Video { e, _ := h.edits.Now(); return e.Video(id) }
	if s := editorNow(t, h, here); s.Now != nil || s.Premiere.On || len(s.Edits) != 0 || s.Helpers == nil || s.Projects == nil {
		t.Errorf("%+v", s)
	}
	code, body := ask(h, here, "POST", "/api/projects", `{"action":"start","name":"Bike review"}`)
	if code != http.StatusOK {
		t.Fatal(code, body)
	}
	list := editorNow(t, h, here).Projects
	if len(list) != 1 || list[0].Name != "Bike review" || list[0].Synced {
		t.Fatal(list)
	}
	press(object{"do": "start", "project": list[0].ID, "app": "final draft"}, http.StatusConflict)
	press(object{"do": "start", "project": "nothing", "app": "resolve"}, http.StatusConflict)
	press(object{"do": "start", "project": list[0].ID, "app": "resolve", "helper": "nobody I know"}, http.StatusConflict)
	press(object{"do": "start", "project": list[0].ID, "app": "resolve"}, http.StatusOK)
	press(object{"do": "step", "step": "cut", "on": true}, http.StatusOK)
	press(object{"do": "add", "kind": "long", "name": ""}, http.StatusConflict)
	press(object{"do": "add", "kind": "long", "name": "The review"}, http.StatusOK)
	press(object{"do": "add", "kind": "short", "name": "The brakes"}, http.StatusOK)
	e := editorNow(t, h, here).Now
	if e == nil || e.Name != "Bike review" || e.App != "resolve" || e.Steps["cut"].State != edits.Done || len(e.Videos) != 2 {
		t.Fatalf("%+v", e)
	}
	long, short := e.Videos[0].ID, e.Videos[1].ID
	press(object{"do": "approve", "video": short, "on": true}, http.StatusConflict) // it has no title
	press(object{"do": "approve", "video": short, "on": true, "post": object{"title": "Loud brakes", "places": []string{"YouTube", "TikTok"}}}, http.StatusOK)
	press(object{"do": "write", "video": long, "post": object{"title": strings.Repeat("x", 101)}}, http.StatusConflict)
	if v := video(short); v.Approved == 0 || !v.Hand || v.Post.Title != "Loud brakes" {
		t.Errorf("%+v", v)
	}
	press(object{"do": "write", "video": short, "post": object{"title": "Louder brakes"}}, http.StatusOK)
	if v := video(short); v.Approved != 0 {
		t.Error("a change to the words left the old approval on them")
	}
	for _, what := range []string{"make", "xml", "open", "look"} { // Premiere's
		press(object{"do": what, "video": short}, http.StatusConflict)
	}
	press(object{"do": "fly"}, http.StatusBadRequest)
	press(object{"do": "show"}, http.StatusOK)
	if s := editorNow(t, h, here); s.Now != nil || len(s.Edits) != 1 || s.Edits[0].Name != "Bike review" {
		t.Errorf("%+v", s)
	}
	if code, _ := ask(h, "8.8.8.8:5000", "GET", "/api/editor", ""); code == http.StatusOK {
		t.Error("the internet can read it")
	}
}
