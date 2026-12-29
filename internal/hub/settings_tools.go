package hub

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Every setting there is, for an AI that is asked about one. The prompter lists its own, which are nearly all of them
// (allsettings.py, from 0.37.0), and changes them by its screens' own rules. Studio has a few. What lets a device or an AI in, holds a
// key or can cut a machine off is left to the person.

const settingsPath = "/assist/settings"

const notHere = "How much you say, and what the person told you for every chat: how_to_behave. Cameras, lights and scenes: the tools for those. AnySync's proxies, project folders and what makes the subtitles: the person, in Settings, Sync and edit. " +
	"What only the person changes, in Settings: the PIN and which devices may use Studio, linking machines, folders for shoots, accounts and keys, what an AI may do, plug-ins, and updates."

type aSetting = object

func (h *Hub) ownSettings() []aSetting {
	years := []object{{"value": 0, "means": "not sure"}}
	for y := 2020; y <= 2030; y++ {
		years = append(years, object{"value": y})
	}
	return []aSetting{
		{"id": "colours", "where": "This machine", "name": "Colours", "does": "The colours of every part of the suite.", "value": h.theme(),
			"choices": []object{{"value": "midnight"}, {"value": "purple"}, {"value": "dark"}, {"value": "blue"}, {"value": "light"}}},
		{"id": "hire_links", "where": "This machine", "name": "Hire links", "does": "Links to GORILLAGEAR's kit for hire on Studio's pages.", "value": !h.snapshot().NoHire, "kind": "on or off"},
		{"id": "premiere_year", "where": "Sync and edit", "name": "Which Premiere do you edit with?", "does": "Edits are made to open in it.", "value": suite.Premiere(h.Dir), "choices": years},
	}
}

// ownChange is what the page's own route is asked for one of them.
func ownChange(id string, value any) (object, bool) {
	switch id {
	case "colours":
		v, ok := value.(string)
		return object{"theme": v}, ok
	case "hire_links":
		v, ok := value.(bool)
		return object{"hire": v}, ok
	case "premiere_year":
		v, ok := value.(float64)
		return object{"premiere": int(v)}, ok && v == float64(int(v))
	}
	return nil, false
}

func isOwn(id string) bool { return id == "colours" || id == "hire_links" || id == "premiere_year" }

func (h *Hub) settingsReads() []mcp.Tool {
	return []mcp.Tool{{Name: "list_settings", Title: "See the settings", Reads: true,
		Description: "Every setting of Studio and the prompter: where it is in Settings, its name there, what it does, how it stands and what it may be. Give find to have only those with a word in them, such as microphone or upload. change_setting changes one.",
		Input:       object{"find": text("Words to look for. Leave it out for all of them")}, Do: withArgs(h.listSettings)}}
}

func (a asker) settingsTools() []mcp.Tool {
	return []mcp.Tool{{Name: "change_setting", Title: "Change a setting", Required: []string{"setting", "value"},
		Description: "Change one setting, when the person asks for it. It answers with how it stands now and how it was, so that it can be put back. Some can't be changed while somebody is reading.",
		Input: object{"setting": text("Its id, from list_settings"),
			"value": object{"type": []string{"string", "number", "boolean"}, "description": "What it is to be: one of its choices, a number within its limits, or true or false"}}, Do: withArgs(a.changeSetting)}}
}

type theirSettings struct {
	Settings []aSetting `json:"settings"`
	NotHere  string     `json:"not_here"`
}

func (h *Hub) listSettings(ctx context.Context, args struct {
	Find string `json:"find"`
}) (any, error) {
	var theirs theirSettings
	out := object{}
	if err := h.app(ctx, thePrompter, "GET", settingsPath, nil, &theirs); err != nil {
		out["prompter"] = "Its settings aren't in this list. " + err.Error()
	}
	list := append(h.ownSettings(), theirs.Settings...)
	if words := strings.Fields(strings.ToLower(args.Find)); len(words) > 0 {
		list = slices.DeleteFunc(list, func(s aSetting) bool {
			data, _ := json.Marshal(s)
			in := strings.ToLower(string(data))
			return slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(in, w) })
		})
		if len(list) == 0 {
			out["note"] = "None has all of those words. Try one word, or leave find out."
		}
	}
	out["settings"], out["not_here"] = list, strings.TrimSpace(notHere+" "+theirs.NotHere)
	return out, nil
}

func (a asker) changeSetting(ctx context.Context, args struct {
	Setting string `json:"setting"`
	Value   any    `json:"value"`
}) (any, error) {
	one := func(list []aSetting) aSetting {
		if i := slices.IndexFunc(list, func(s aSetting) bool { return s["id"] == args.Setting }); i >= 0 {
			return list[i]
		}
		return nil
	}
	if isOwn(args.Setting) {
		was := one(a.ownSettings())
		send, ok := ownChange(args.Setting, args.Value)
		if !ok {
			return nil, mcp.Refusal("That isn't one of its choices. list_settings has them.")
		}
		r := asRequest(ctx, send)
		r.RemoteAddr = "127.0.0.1:0"
		if err := a.Hub.change(r); err != nil {
			return a.did("Change a setting", nil, asRefusal(err))
		}
		now := one(a.ownSettings())
		now["was"] = was["value"]
		return a.did("Change the setting “"+now["name"].(string)+"”", now, nil)
	}
	var theirs theirSettings
	if err := a.app(ctx, thePrompter, "GET", settingsPath, nil, &theirs); err != nil {
		return nil, err
	}
	s := one(theirs.Settings)
	if s == nil {
		return nil, mcp.Refusal("There's no setting with that id. list_settings has them all, and says which are the person's own to change.")
	}
	name, _ := s["name"].(string)
	do := func(ctx context.Context) (any, error) {
		var got object
		err := a.app(ctx, thePrompter, "POST", settingsPath, object{"id": args.Setting, "value": args.Value}, &got)
		return got, err
	}
	if s["can_send_things_out"] == true {
		to, _ := json.Marshal(args.Value)
		return a.wait("setting "+args.Setting+" "+string(to), "change the setting “"+short(name, 60)+"” to "+short(string(to), 80), "It can have something sent out of this machine.", do)
	}
	said, err := do(ctx)
	return a.did("Change the setting “"+short(name, 60)+"”", said, err)
}
