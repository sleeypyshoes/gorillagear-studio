package hub

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/ai"
	"github.com/sleeypyshoes/gorillagear-studio/internal/behave"
	"github.com/sleeypyshoes/gorillagear-studio/internal/plugins"
	"github.com/sleeypyshoes/gorillagear-studio/internal/postiz"
)

// What a set-up is made of, apart from the cameras, which Multicam joins by itself. Each thing is an item with a name, so that two
// machines can compare them one by one:
//
//	after                what happens after filming (PiPrompter)
//	prompter.<account>   Google Drive, AssemblyAI, Auphonic, Claude (PiPrompter)
//	ai.provider.<id>     an AI and its key
//	ai.choices           which AI does what
//	ai.sound.<id>        a sound service's key
//	behave               how an AI behaves in a chat (behave.go). A project's own go with the project
//	postiz, home         Postiz, and Home Assistant (Multicam)
//	plugin.<id>          an added plug-in, which arrives switched off
//	room.<id>            a set-up of the 3D room builder (rooms.go). The room that is open in it stays on its own machine

type aiItem struct {
	Provider ai.Provider `json:"provider"`
	Key      string      `json:"key"`
}

type aiChoices struct {
	Default  string            `json:"default"`
	Features map[string]string `json:"features"`
}

type soundItem struct {
	Key    string `json:"key"`
	Region string `json:"region"`
}

type postizItem struct {
	URL    string            `json:"url"`
	Key    string            `json:"key"`
	Choose map[string]string `json:"choose"`
}

type pluginItem struct {
	Plugin plugins.Plugin `json:"plugin"`
	HTML   string         `json:"html"`
	Code   string         `json:"code"`
}

type roomItem struct {
	Name string          `json:"name"`
	Room json.RawMessage `json:"room"`
}

// mostRooms is how much of rooms goes along, in bytes. A room has come to about 40 KB at the most.
const mostRooms = 8 << 20

type prompterSetup struct {
	Version  int                        `json:"version"`
	After    json.RawMessage            `json:"after,omitempty"`
	Accounts map[string]json.RawMessage `json:"accounts,omitempty"`
}

func groupOf(item string) string {
	switch {
	case item == "after":
		return copyAfter
	case strings.HasPrefix(item, "plugin."):
		return copyPlugins
	case strings.HasPrefix(item, "room."):
		return copyRooms
	}
	return copyAccounts
}

// appOf is the app that has to be open to read or change an item, if any.
func appOf(item string) string {
	switch {
	case item == "after" || strings.HasPrefix(item, "prompter."):
		return thePrompter
	case item == "home":
		return cameras
	}
	return ""
}

func isNone(v json.RawMessage) bool { return len(v) == 0 || string(v) == "null" }

// onlyHere: an address that means something else on another machine, such as a model that runs on this one.
func onlyHere(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	ip, err := netip.ParseAddr(u.Hostname())
	return u.Hostname() == "localhost" || err == nil && ip.IsLoopback()
}

func (h *Hub) usable(ctx context.Context, id string, open bool) bool {
	a, ok := find(h.Apps(ctx), id)
	return ok && a.Installed && (open || a.Running)
}

// copyItems is everything in these groups that there is here, and why a group couldn't be read. open: an app that is closed may be
// opened for it.
func (h *Hub) copyItems(ctx context.Context, groups []string, open bool) (map[string]json.RawMessage, map[string]string) {
	items, failed := map[string]json.RawMessage{}, map[string]string{}
	put := func(name string, v any) {
		if data, err := json.Marshal(v); err == nil {
			items[name] = data
		}
	}
	after, accounts := slices.Contains(groups, copyAfter), slices.Contains(groups, copyAccounts)
	if (after || accounts) && h.usable(ctx, thePrompter, open) {
		var p prompterSetup
		if err := h.app(ctx, thePrompter, "POST", "/copy-setup/give", map[string]bool{"accounts": accounts}, &p); err != nil {
			for group, wanted := range map[string]bool{copyAfter: after, copyAccounts: accounts} {
				if wanted {
					failed[group] = sayWhy(err)
				}
			}
		} else {
			if after && !isNone(p.After) {
				put("after", p.After)
			}
			for name, v := range p.Accounts {
				if accounts && !isNone(v) {
					put("prompter."+name, v)
				}
			}
		}
	}
	if accounts {
		if r, set, err := h.behaving().Read(); err == nil && set {
			put("behave", r)
		}
		if h.usable(ctx, cameras, open) {
			var got struct {
				Home json.RawMessage `json:"home"`
			}
			if err := h.multicam(ctx, "POST", "/api/setup/accounts/give", struct{}{}, &got); err != nil {
				failed[copyAccounts] = sayWhy(err)
			} else if !isNone(got.Home) {
				put("home", got.Home)
			}
		}
		if err := h.aiItems(put); err != nil {
			failed[copyAccounts] = "The AIs' keys couldn't be read on " + h.name() + "."
		}
	}
	if slices.Contains(groups, copyPlugins) {
		for _, a := range h.store().List() {
			if d, err := h.store().Draft(a.ID); err == nil {
				put("plugin."+d.ID, pluginItem{d.Plugin, d.HTML, d.Code})
			}
		}
	}
	if slices.Contains(groups, copyRooms) {
		h.rooms.mu.Lock()
		setups := h.listedSetups()
		h.rooms.mu.Unlock()
		size := 0
		for _, k := range setups.good {
			if size += len(k.Room); size > mostRooms {
				failed[copyRooms] = "There are too many on " + h.name() + " to copy."
				break
			}
			put("room."+k.ID, roomItem{k.Name, k.Room})
		}
	}
	return items, failed
}

func (h *Hub) aiItems(put func(string, any)) error {
	s := h.aiStore()
	now, err := s.Settings()
	if err != nil {
		return err
	}
	choices, stays := aiChoices{Default: now.Default, Features: map[string]string{}}, map[string]bool{}
	for _, p := range now.Providers {
		if stays[p.ID] = onlyHere(p.URL); stays[p.ID] {
			continue
		}
		key, err := s.Key(p.ID)
		if err != nil {
			return err
		}
		put("ai.provider."+p.ID, aiItem{p, key})
	}
	if stays[choices.Default] {
		choices.Default = ""
	}
	for feature, id := range now.Features {
		if !stays[id] {
			choices.Features[feature] = id
		}
	}
	if choices.Default != "" || len(choices.Features) > 0 {
		put("ai.choices", choices)
	}
	for id := range ai.Sound {
		if key, err := s.Key(id); err != nil {
			return err
		} else if key != "" {
			put("ai.sound."+id, soundItem{key, now.Services[id].Region})
		}
	}
	c, k, err := h.postizClient()
	if err != nil {
		return err
	}
	if c.Key != "" && !onlyHere(k.URL) {
		put("postiz", postizItem{k.URL, c.Key, k.Choose})
	}
	return nil
}

// putItems puts them in here. It says which went in, and by group why one didn't.
func (h *Hub) putItems(ctx context.Context, items map[string]json.RawMessage) (put []string, failed map[string]string) {
	failed = map[string]string{}
	did := func(names []string, err error) {
		for _, name := range names {
			if err == nil {
				put = append(put, name)
			} else {
				failed[groupOf(name)] = sayWhy(err)
			}
		}
	}
	var theirs, rest []string
	p := prompterSetup{Version: 1, Accounts: map[string]json.RawMessage{}}
	for _, name := range slices.Sorted(maps.Keys(items)) {
		account, isTheirs := strings.CutPrefix(name, "prompter.")
		switch {
		case isNone(items[name]):
		case name == "after":
			p.After, theirs = items[name], append(theirs, name)
		case isTheirs:
			p.Accounts[account], theirs = items[name], append(theirs, name)
		default:
			rest = append(rest, name)
		}
	}
	if len(theirs) > 0 {
		err := h.app(ctx, thePrompter, "POST", "/copy-setup/take", p, nil)
		did(theirs, err)
	}
	// What an AI is chosen for can only be set once it is there.
	slices.SortStableFunc(rest, func(a, b string) int { return choicesLast(a) - choicesLast(b) })
	for _, name := range rest {
		did([]string{name}, h.putItem(ctx, name, items[name]))
	}
	return put, failed
}

func choicesLast(item string) int {
	if item == "ai.choices" {
		return 1
	}
	return 0
}

var errItem = problem(http.StatusBadRequest, "Something in it wasn't understood.")

func (h *Hub) putItem(ctx context.Context, name string, v json.RawMessage) error {
	s := h.aiStore()
	kind, id := name, ""
	for _, start := range []string{"ai.provider.", "ai.sound.", "plugin.", "room."} {
		if rest, ok := strings.CutPrefix(name, start); ok {
			kind, id = start, rest
		}
	}
	switch kind {
	case "behave":
		var r behave.Rules
		if json.Unmarshal(v, &r) != nil {
			return errItem
		}
		_, err := h.behaving().Change(func(now *behave.Rules) { *now = r })
		return err
	case "home":
		return h.multicam(ctx, "POST", "/api/setup/accounts/take", map[string]json.RawMessage{"home": v}, nil)
	case "ai.provider.":
		var a aiItem
		if json.Unmarshal(v, &a) != nil || a.Provider.ID != id || ai.NewID(id) != id || !slices.Contains([]string{ai.Claude, ai.Gemini, ai.Compatible}, a.Provider.Type) {
			return errItem
		}
		if a.Provider.Type == ai.Compatible {
			address, err := ai.CleanURL(a.Provider.URL)
			if err != nil {
				return errItem
			}
			a.Provider.URL = address
		}
		return s.Save(a.Provider, a.Key)
	case "ai.sound.":
		var a soundItem
		if json.Unmarshal(v, &a) != nil || ai.Sound[id] == "" || a.Key == "" || a.Region != "" && !slices.Contains(ai.Regions[id], a.Region) {
			return errItem
		}
		if err := s.SetKey(id, a.Key); err != nil {
			return err
		}
		if len(ai.Regions[id]) == 0 {
			return nil
		}
		return s.SetRegion(id, a.Region)
	case "ai.choices":
		var c aiChoices
		if json.Unmarshal(v, &c) != nil {
			return errItem
		}
		now, err := s.Settings()
		if err != nil {
			return err
		}
		if _, ok := now.Find(c.Default); ok {
			if err := s.SetDefault(c.Default); err != nil {
				return err
			}
		}
		for feature, to := range c.Features {
			if _, ok := now.Find(to); ok {
				if err := s.SetFeature(feature, to); err != nil {
					return err
				}
			}
		}
		return nil
	case "postiz":
		var p postizItem
		if json.Unmarshal(v, &p) != nil || p.Key == "" {
			return errItem
		}
		if p.URL != postiz.Cloud {
			if u, err := url.Parse(p.URL); err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
				return errItem
			}
		}
		if err := h.keepPostiz(postizKept{URL: p.URL, Choose: p.Choose}); err != nil {
			return err
		}
		return s.SetKey(postizID, p.Key)
	case "plugin.":
		var p pluginItem
		if json.Unmarshal(v, &p) != nil || p.Plugin.ID != id {
			return errItem
		}
		return h.store().Keep(plugins.Draft{Plugin: p.Plugin, HTML: p.HTML, Code: p.Code})
	case "room.":
		var r roomItem
		if json.Unmarshal(v, &r) != nil || len(r.Room) > mostRoom {
			return errItem
		}
		_, err := h.keepRoomSetup(id, r.Name, r.Room)
		return err
	}
	return errItem // from a newer version
}

// removeItems takes away what came with a copy and wasn't here before.
func (h *Hub) removeItems(ctx context.Context, items []string) error {
	var problems []error
	gone := prompterSetup{Version: 1, Accounts: map[string]json.RawMessage{}}
	for _, name := range items {
		if account, ok := strings.CutPrefix(name, "prompter."); ok {
			gone.Accounts[account] = json.RawMessage("null")
		} else if name == "home" {
			problems = append(problems, h.multicam(ctx, "POST", "/api/setup/accounts/take", map[string]any{"home": nil}, nil))
		} else if id, ok := strings.CutPrefix(name, "ai.provider."); ok {
			problems = append(problems, h.aiStore().Remove(id))
		} else if id, ok := strings.CutPrefix(name, "ai.sound."); ok {
			problems = append(problems, h.aiStore().SetKey(id, ""))
		} else if name == "behave" {
			problems = append(problems, h.behaving().Forget())
		} else if name == "postiz" {
			problems = append(problems, h.aiStore().SetKey(postizID, ""))
		} else if id, ok := strings.CutPrefix(name, "plugin."); ok {
			if err := h.store().Remove(id); err != nil && !errors.Is(err, fs.ErrNotExist) {
				problems = append(problems, err)
			}
		} else if id, ok := strings.CutPrefix(name, "room."); ok {
			problems = append(problems, h.removeSetup(id))
		} // the choices went with the AIs they were for
	}
	if len(gone.Accounts) > 0 {
		problems = append(problems, h.app(ctx, thePrompter, "POST", "/copy-setup/take", gone, nil))
	}
	return errors.Join(problems...)
}

// removeAccounts signs out of everything here and deletes the keys. It goes on when one of them can't be, and then says so.
func (h *Hub) removeAccounts(ctx context.Context) error {
	s := h.aiStore()
	var problems []error
	// Everything there is a key for, also what this version doesn't know.
	kept, err := s.Kept()
	problems = append(problems, err)
	for _, id := range kept {
		problems = append(problems, s.SetKey(id, ""))
	}
	now, err := s.Settings()
	problems = append(problems, err)
	for _, p := range now.Providers {
		if !onlyHere(p.URL) {
			problems = append(problems, s.Remove(p.ID))
		}
	}
	problems = append(problems, h.behaving().Forget()) // what they told their AI is theirs too
	var left []string
	if err := errors.Join(problems...); err != nil {
		left = append(left, "The AIs' keys: "+sayWhy(err))
	}
	if h.usable(ctx, thePrompter, true) {
		all := prompterSetup{Version: 1, Accounts: map[string]json.RawMessage{}}
		for _, name := range []string{"drive", "assemblyai", "auphonic", "claude"} {
			all.Accounts[name] = json.RawMessage("null")
		}
		if err := h.app(ctx, thePrompter, "POST", "/copy-setup/take", all, nil); err != nil {
			left = append(left, sayWhy(err))
		}
	}
	if h.usable(ctx, cameras, true) {
		if err := h.multicam(ctx, "POST", "/api/setup/accounts/take", map[string]any{"home": nil}, nil); err != nil {
			left = append(left, "Home Assistant: "+sayWhy(err))
		}
	}
	if len(left) > 0 {
		return problem(http.StatusConflict, "Not everything came off %s, so don't hand it over yet. %s", h.name(), strings.Join(left, " "))
	}
	return nil
}

func removeFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// sumOf tells whether two values are the same, whatever order their fields are in.
func sumOf(v json.RawMessage) string {
	d := json.NewDecoder(bytes.NewReader(v))
	d.UseNumber()
	var x any
	if d.Decode(&x) != nil {
		return ""
	}
	data, _ := json.Marshal(x)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:16])
}

// ---- In words, without any key

// copySummary is what a page shows of a machine's set-up: names and numbers.
type copySummary struct {
	Cameras  []string `json:"cameras"` // such as "4 cameras"
	After    string   `json:"after"`
	Accounts []string `json:"accounts"`
	Plugins  []string `json:"plugins"`
}

var promptersOwn = map[string]string{"drive": "Google Drive", "assemblyai": "AssemblyAI", "auphonic": "Auphonic", "claude": "Claude"}

// accountName is what an account is called, or "" for what isn't one.
func accountName(item string, v json.RawMessage) string {
	if id, ok := strings.CutPrefix(item, "prompter."); ok {
		return promptersOwn[id]
	}
	if id, ok := strings.CutPrefix(item, "ai.sound."); ok {
		return ai.Sound[id]
	}
	if strings.HasPrefix(item, "ai.provider.") {
		var a aiItem
		json.Unmarshal(v, &a)
		return short(a.Provider.Name, 40)
	}
	return map[string]string{"home": "Home Assistant", "postiz": "Postiz"}[item]
}

func countKit(set json.RawMessage) []string {
	list := []string{}
	var all map[string]json.RawMessage
	json.Unmarshal(set, &all)
	for _, k := range [][2]string{{"cameras", "camera"}, {"lights", "light"}, {"looks", "look"}, {"scenes", "scene"}, {"devices", "moving device"}} {
		var some []json.RawMessage
		if json.Unmarshal(all[k[0]], &some) == nil && len(some) > 0 {
			list = append(list, plural(len(some), k[1]))
		}
	}
	return list
}

// copySummary opens nothing: what is in a closed app isn't counted.
func (h *Hub) copySummary(ctx context.Context) copySummary {
	s := copySummary{Cameras: []string{}, Accounts: []string{}, Plugins: []string{}}
	items, _ := h.copyItems(ctx, []string{copyAfter, copyAccounts, copyPlugins}, false)
	for _, item := range slices.Sorted(maps.Keys(items)) {
		if name := accountName(item, items[item]); name != "" && !slices.Contains(s.Accounts, name) {
			s.Accounts = append(s.Accounts, name)
		}
		if strings.HasPrefix(item, "plugin.") {
			var p pluginItem
			json.Unmarshal(items[item], &p)
			s.Plugins = append(s.Plugins, short(p.Plugin.Name, 40))
		}
	}
	var after struct {
		Delivery struct {
			To string `json:"destination"`
		} `json:"delivery"`
	}
	if json.Unmarshal(items["after"], &after) == nil && items["after"] != nil {
		if s.After = "Finished work stays on it"; after.Delivery.To == "drive" {
			s.After = "Sends finished work to Google Drive"
		}
	}
	if h.usable(ctx, cameras, false) {
		all := map[string]json.RawMessage{}
		for _, path := range []string{"/api/state", "/api/lights", "/api/scenes"} {
			var got map[string]json.RawMessage
			if h.app(ctx, cameras, "GET", path, nil, &got) == nil {
				for _, k := range []string{"cameras", "lights", "looks", "scenes"} {
					if v, ok := got[k]; ok {
						all[k] = v
					}
				}
			}
		}
		set, _ := json.Marshal(all)
		s.Cameras = countKit(set)
	}
	return s
}

// isSetUp: whether somebody has set this machine up, so that it isn't just made like another.
func (h *Hub) isSetUp(ctx context.Context) bool {
	s := h.copySummary(ctx)
	return len(s.Cameras)+len(s.Accounts)+len(s.Plugins) > 0 || strings.Contains(s.After, "Drive") || h.used().Turn > 0 || len(h.listed()) > 0
}
