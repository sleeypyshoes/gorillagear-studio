package hub

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/behave"
	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// greeted is what an AI reads as it connects.
func greeted(t *testing.T, h *Hub, key string) string {
	t.Helper()
	_, body := ask(h, here, "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"x","version":"1"}}}`, "Authorization", "Bearer "+key)
	var got struct{ Result struct{ Instructions string } }
	if json.Unmarshal([]byte(body), &got) != nil || got.Result.Instructions == "" {
		t.Fatal(body)
	}
	return got.Result.Instructions
}

func set(t *testing.T, h *Hub, change string, want int) string {
	t.Helper()
	code, body := ask(h, here, "POST", "/api/connector/behave", change)
	if code != want {
		t.Fatal(change, code, body)
	}
	return body
}

func TestHowAnAIBehaves(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.All)
	film := made(t, h, "/api/projects", `{"name":"The Last Shot"}`)
	said := greeted(t, h, key)
	contains(t, "as it comes", said, sayTalk[behave.Brief], sayTake[behave.Silent], "the check before footage is cleared")
	if at := strings.Index(said, sayTake[behave.Silent]); at > 1000 {
		t.Error("too far down for an AI that reads only the beginning:", at)
	}
	if said, _ := use(t, h, key, "list_projects", `{}`); strings.Contains(said, howKey) {
		t.Error("told again with nothing changed:", said)
	}

	// Changed on the page while a chat is open: the next answer has it, once
	set(t, h, `{"talk":"chatty","words":"Camera A is the wide one."}`, 200)
	set(t, h, `{"project":"`+film+`","take":"answers","words":"The guest is Sam."}`, 200)
	said, _ = use(t, h, key, "list_projects", `{}`)
	contains(t, "the next answer", said, sayTalk[behave.Chatty], "Camera A is the wide one.", "The guest is Sam.", "just changed")
	if said, _ := use(t, h, key, "list_projects", `{}`); strings.Contains(said, howKey) {
		t.Error("told twice:", said)
	}
	contains(t, "a new chat", greeted(t, h, key), sayTalk[behave.Chatty], "Camera A is the wide one.", "The guest is Sam.", film)
	said, _ = use(t, h, key, "studio_status", `{}`)
	contains(t, "studio_status", said, `"how_to_behave":{`, "The guest is Sam.")
	_, page := ask(h, here, "GET", "/api/connector", "")
	contains(t, "the page", page, `"behave":{"talk":"chatty","take":"silent","words":"Camera A is the wide one.","projects":[{"id":"`+film+`","name":"The Last Shot","take":"answers","words":"The guest is Sam."}]}`)

	contains(t, "not a choice", set(t, h, `{"talk":"rude"}`, 400), "one of the choices")
	contains(t, "too long", set(t, h, `{"words":"`+strings.Repeat("a", 2001)+`"}`, 400), "2000 characters")
	set(t, h, `{"project":"nope","talk":"brief"}`, 404)
	set(t, h, `{"project":"`+film+`","usual":true}`, 200)
	if own := h.ownRules(); len(own) != 0 {
		t.Error("not back to the usual:", own)
	}
	// Another device needs to have signed in with the PIN, as for the rest of the connector
	if code, _ := ask(h, "192.168.1.30:5000", "POST", "/api/connector/behave", `{"talk":"brief"}`); code == 200 || h.usualRules().Talk != behave.Chatty {
		t.Error("anyone on the Wi-Fi can change it", code)
	}
}

func TestFromNowOn(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.All)
	film := made(t, h, "/api/projects", `{"name":"The Last Shot"}`)
	do := func(args string) string {
		t.Helper()
		said, ok := use(t, h, key, howKey, args)
		if !ok {
			t.Fatal(args, said)
		}
		return said
	}
	do(`{"add":"Always do two takes."}`)
	contains(t, "under the first", do(`{"add":"Camera A is the wide one.","say":"chatty"}`), `"was":{`, `"instructions":"Always do two takes."`)
	if r := h.usualRules(); r != (behave.Rules{Talk: behave.Chatty, Take: behave.Silent, Words: "Always do two takes.\nCamera A is the wide one."}) {
		t.Errorf("%+v", r)
	}
	do(`{"instructions":"Always do three takes."}`)
	contains(t, "as it stands", do(`{}`), "Always do three takes.", "chatty")
	do(`{"instructions":""}`)
	do(`{"project":"` + film + `","say":"brief","while_recording":"answers","add":"The guest is Sam."}`)
	do(`{"project":"` + film + `","say":"usual"}`)
	if r, _, _ := h.running().Behave(film); r != (behave.Rules{Take: behave.Answers, Words: "The guest is Sam."}) || h.usualRules().Words != "" {
		t.Errorf("%+v %+v", r, h.usualRules())
	}
	for args, why := range map[string]string{`{"say":"usual"}`: "for a project", `{"project":"nope","say":"brief"}`: "running order", `{"say":"rude"}`: "one of the choices", `{"add":"` + strings.Repeat("a", 2001) + `"}`: "too long"} {
		if said, ok := use(t, h, key, howKey, args); ok || !strings.Contains(said, why) {
			t.Error(args, said)
		}
	}
	if said, ok := use(t, h, connectAI(t, h, connect.Look), howKey, `{"say":"brief"}`); ok {
		t.Error("one that may only look changed it", said)
	}
}

func TestWhetherItSpeaksInATake(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.All)
	film := made(t, h, "/api/projects", `{"name":"The Last Shot"}`)
	part := made(t, h, "/api/projects/"+film+"/parts", `{"name":"Intro","kind":"freestyle"}`)
	pretendApp(t, h, "piprompter", map[string]string{"/control": readingNow})
	start := func() string {
		t.Helper()
		said, ok := use(t, h, key, "control_prompter", `{"do":"freestyle"}`)
		if !ok {
			t.Fatal(said)
		}
		return said
	}
	contains(t, "as it comes", start(), "until it has stopped: your voice", "without a word", "never read it out")
	set(t, h, `{"project":"`+film+`","take":"answers"}`, 200)
	contains(t, "in no project", start(), "without a word")
	said, _ := use(t, h, key, "film_part", `{"project":"`+film+`","part":"`+part+`"}`)
	contains(t, "filming its part", said, howKey+"_here", sayTake[behave.Answers])
	contains(t, "in the project", start(), "speak only if the person speaks to you", "never read it out")
	set(t, h, `{"take":"answers"}`, 200)
	set(t, h, `{"project":"`+film+`","take":"silent"}`, 200)
	contains(t, "the other way round", start(), "without a word")
}
