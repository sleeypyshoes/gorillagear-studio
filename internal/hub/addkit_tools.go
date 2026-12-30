package hub

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
)

// Finding, adding, naming and removing kit: the lights, blinds, LED strips and cameras that Multicam has. An AI looks for
// what is around, and what it finds is kept here under a short id. It then adds one by that id alone, so an address, a
// Bluetooth key or a Home Assistant name never has to go through it, and only something that was really found can be added.
// Adding and removing wait for the person's yes, like anything else that isn't undone in a press.

const (
	foundFor  = 30 * time.Minute // how long something found can be added
	mostFound = 400
	mostHome  = 150 // of Home Assistant's, in one answer
)

// foundKit is one thing that was found, and what Multicam is told to add it.
type foundKit struct {
	Is    string // light, home_assistant, led_strip, camera
	Name  string
	About string // what it is, for the person
	Not   string // why it can't be added
	Ask   string // kind, blind or wifi: what has to be said with it
	path  string
	send  object
	slow  bool // adding it can take longer than one answer from Multicam is waited for
	at    time.Time
}

type kitFinds struct {
	mu   sync.Mutex
	n    int
	list map[string]foundKit
}

func (k *kitFinds) keep(f foundKit, now time.Time) string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.list == nil {
		k.list = map[string]foundKit{}
	}
	for id, old := range k.list {
		if now.Sub(old.at) > foundFor || len(k.list) >= mostFound {
			delete(k.list, id)
		}
	}
	k.n++
	f.at = now
	id := "f" + strconv.Itoa(k.n)
	k.list[id] = f
	return id
}

func (k *kitFinds) get(id string, now time.Time) (foundKit, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	f, ok := k.list[strings.ToLower(strings.TrimSpace(id))]
	return f, ok && now.Sub(f.at) <= foundFor
}

func (k *kitFinds) drop(id string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.list, strings.ToLower(strings.TrimSpace(id)))
}

const kitByHand = "What only the person can add, in Multicam under Cameras: a camera that needs its user name and password typed (a Sony over the network cable or Wi-Fi with Access Authentication), an action camera on a Wi-Fi whose password isn't known here yet, and a camera on a relay box. A gimbal or a slider is added under its plug-in. open_page shows them the screen."

func (a asker) addKitTools() []mcp.Tool {
	is := func(what string) object { return pick(what, "light", "blind_or_air", "camera") }
	return []mcp.Tool{
		{Name: "find_kit", Title: "Look for kit to add", Required: []string{"look_for"},
			Description: "Look for what could be added to the studio: lights nearby over Bluetooth, the lights, plugs, blinds, fans and air conditioning in Home Assistant, the strips of an LED controller, and cameras (Sony cameras on the network, action cameras over Bluetooth, webcams and USB cameras). It changes nothing. Looking for everything takes up to half a minute. Each thing found has an id for add_kit, which is good for half an hour. What is here already is in studio_kit and camera_status. " + kitByHand,
			Input: object{"look_for": pick("What to look for", "everything", "lights", "home_assistant", "led_strips", "cameras"),
				"led_controller": text("For LED strips: the address of the WLED controller, as the person gave it, such as http://wled-desk.local. They are not looked for by themselves")},
			Do: withArgs(a.findKit)},
		{Name: "add_kit", Title: "Add a light, a device or a camera", Required: []string{"found"}, Risky: true,
			Description: "Add one thing that find_kit found, and name it. The person says yes in Studio first, where they see what it is, unless they let you do what they ask. A light nearby takes up to a minute to join. Afterwards arrange_room puts it on the map, set_lights and set_camera set it, and save_setup keeps it in a look or a scene. Not while anything records.",
			Input: object{"found": text("Its id, from find_kit"), "name": text("What to call it. Leave it out for the name it has"),
				"kind":       pick("For a light nearby that doesn't say what it can do. Ask the person", "white", "colour"),
				"is_a_blind": yesNo("For something Home Assistant doesn't describe: true once the person has said it is a blind or a curtain, and not a door or a gate"),
				"wifi":       text("For an action camera: the name of the Wi-Fi it should join, from find_kit's wifi_known_here")},
			Do: withArgs(a.addKit)},
		{Name: "change_kit", Title: "Rename a light, a device or a camera, or try it again", Required: []string{"is", "id"},
			Description: "Rename a light, an LED strip, a blind, a fan, the air conditioning or a camera. For a camera also: switch it on or off in Multicam (off, it stays in the list and nothing looks for it), or try_again to connect to it afresh. For a light, try_again asks every light whether it still answers. Nothing here can wake a camera or a relay box that has no power, or one that went to sleep with its Bluetooth off: say so, and what to press. Switching a camera off or trying it again is refused while anything records.",
			Input: object{"is": is("What it is"), "id": text("Its id, from studio_kit or camera_status"), "name": text("Its new name"),
				"on": yesNo("A camera: true to use it, false to leave it be"), "try_again": yesNo("true: connect again, and say how it went")},
			Do: withArgs(a.changeKit)},
		{Name: "remove_kit", Title: "Remove a light, a device or a camera", Required: []string{"is", "id"}, Risky: true,
			Description: "Take a light, an LED strip, a blind, a fan, the air conditioning or a camera out of the studio. Only when the person asks for it. The person says yes in Studio first, unless they let you do what they ask. It can't be undone, but it can be added again: a light nearby is freed for its own app, and what came from Home Assistant stays there as it is. Not while anything records.",
			Input: object{"is": is("What it is"), "id": text("Its id, from studio_kit or camera_status"),
				"gone_for_good": yesNo("A light that can't be reached any more, because it was reset, sold or broke: true forgets it here without telling the light")},
			Do: withArgs(a.removeKit)},
	}
}

func signalWords(rssi *float64) string {
	switch {
	case rssi == nil:
		return ""
	case *rssi >= -60:
		return "strong signal"
	case *rssi >= -75:
		return "fair signal"
	}
	return "weak signal, so move it closer before adding it"
}

// kitHere is what Multicam has already.
type lightHere struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Problem string `json:"problem"`
}

type kitHere struct {
	Lights []lightHere `json:"lights"`
	Air    []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Kind string `json:"kind"`
	} `json:"air"`
	Progress *struct {
		Words string `json:"words"`
	} `json:"progress"`
}

type camerasHere struct {
	Cameras []struct {
		ID      string         `json:"id"`
		Name    string         `json:"name"`
		Driver  string         `json:"driver"`
		Enabled bool           `json:"enabled"`
		Options map[string]any `json:"options"`
		State   struct {
			Connected  bool   `json:"connected"`
			Connecting bool   `json:"connecting"`
			Error      string `json:"error"`
			Recording  bool   `json:"recording"`
		} `json:"state"`
	} `json:"cameras"`
}

func (a asker) findKit(ctx context.Context, args struct {
	For        string `json:"look_for"`
	Controller string `json:"led_controller"`
}) (any, error) {
	all := args.For == "everything" || args.For == ""
	if !all && !slices.Contains([]string{"lights", "home_assistant", "led_strips", "cameras"}, args.For) {
		return nil, mcp.Refusal("look_for is everything, lights, home_assistant, led_strips or cameras.")
	}
	now := time.Now()
	found, missed := []object{}, []object{}
	row := func(f foundKit) {
		o := object{"found": a.finds.keep(f, now), "is": f.Is, "name": f.Name, "about": f.About, "can_add": f.Not == ""}
		if f.Not != "" {
			o["why_not"] = f.Not
		}
		ask := f.Ask
		if f.Not != "" {
			ask = ""
		}
		switch ask {
		case "kind":
			o["say_with_it"] = "kind: ask the person whether it is white only, or white and colour"
		case "blind":
			o["say_with_it"] = "is_a_blind: Home Assistant doesn't say what this is, so ask the person whether it is a blind or a curtain"
		case "wifi":
			o["say_with_it"] = "wifi: one of wifi_known_here"
		}
		found = append(found, o)
	}
	miss := func(what string, err error) {
		why := "It couldn't be looked for."
		if r, ok := err.(mcp.Refusal); ok {
			why = string(r)
		}
		missed = append(missed, object{"what": what, "why": why})
	}
	out := object{}

	if all || args.For == "lights" {
		var got struct {
			Found []struct {
				Key    string   `json:"key"`
				Name   string   `json:"name"`
				Signal *float64 `json:"signal"`
				Free   bool     `json:"free"`
				Joined bool     `json:"joined"`
				UID    string   `json:"uid"`
				Kind   string   `json:"kind"`
			} `json:"found"`
		}
		if err := a.app(ctx, cameras, "POST", "/api/lights/find", object{}, &got); err != nil {
			miss("lights nearby", err)
		}
		for _, l := range got.Found {
			f := foundKit{Is: "light", Name: short(cmp.Or(l.Name, "Light"), 60), path: "/api/lights", send: object{"key": l.Key}, slow: true}
			about := []string{"A light nearby, over Bluetooth"}
			if l.UID != "" {
				about = append(about, "BT UID "+short(l.UID, 20)+", which is printed on the light or shown in its menu")
			}
			switch l.Kind {
			case "white":
				about = append(about, "white only")
			case "colour":
				about = append(about, "white and colour")
			default:
				f.Ask = "kind"
			}
			if l.Kind != "" {
				f.send["kind"] = l.Kind
			}
			if s := signalWords(l.Signal); s != "" {
				about = append(about, s)
			}
			switch {
			case l.Joined:
				about = append(about, "adding it stopped part way before, and adding it again finishes that")
			case !l.Free:
				f.Not = "It belongs to another app, or to another Studio. Free it there, or reset the light, then look again."
			}
			f.About = strings.Join(about, ", ") + "."
			row(f)
		}
	}

	if all || args.For == "home_assistant" {
		var got struct {
			Found []struct {
				Entity string `json:"entity"`
				Name   string `json:"name"`
				Area   string `json:"area"`
				Kind   string `json:"kind"`
				Plug   bool   `json:"plug"`
				Air    bool   `json:"air"`
				Away   bool   `json:"away"`
				Unsure bool   `json:"unsure"`
				Added  bool   `json:"added"`
			} `json:"found"`
		}
		if err := a.app(ctx, cameras, "GET", "/api/lights/home", nil, &got); err != nil {
			miss("Home Assistant", err)
		}
		here, more := 0, 0
		for _, e := range got.Found {
			if e.Added {
				here++
				continue
			}
			if len(found) >= mostHome {
				more++
				continue
			}
			what := "A light"
			switch {
			case e.Air && e.Unsure:
				what = "Something that opens and closes"
			case e.Air:
				what = map[string]string{"blind": "A blind or a curtain", "fan": "A fan", "air": "The air conditioning", "ac": "The air conditioning"}[e.Kind]
				if what == "" {
					what = "A " + short(e.Kind, 20)
				}
			case e.Plug:
				what = "A smart plug. Only add one the person names: it may power a computer or a drive"
			case e.Kind == "colour":
				what = "A light, white and colour"
			case e.Kind == "white":
				what = "A light, white only"
			case e.Kind != "":
				what = "A light that only dims"
			}
			what += ", in Home Assistant"
			if e.Area != "" {
				what += ", in " + short(e.Area, 40)
			}
			f := foundKit{Is: "home_assistant", Name: short(e.Name, 60), About: what + ".", path: "/api/lights/home/add", send: object{"entity": e.Entity}}
			if e.Unsure {
				f.Ask = "blind"
			}
			if e.Away {
				f.About += " Home Assistant can't reach it now."
			}
			row(f)
		}
		if here > 0 {
			out["home_assistant_here_already"] = here
		}
		if more > 0 {
			out["home_assistant_more"] = fmt.Sprintf("%d more are not listed. The person sees them all in Room, Add a device.", more)
		}
	}

	if strip := strings.TrimSpace(args.Controller); strip != "" && (all || args.For == "led_strips") {
		var got struct {
			URL    string `json:"url"`
			Name   string `json:"name"`
			Strips []struct {
				Seg   int    `json:"seg"`
				Name  string `json:"name"`
				LEDs  int    `json:"leds"`
				Added bool   `json:"added"`
			} `json:"strips"`
		}
		if err := a.app(ctx, cameras, "POST", "/api/lights/strips", object{"url": strip}, &got); err != nil {
			miss("LED strips", err)
		}
		for _, s := range got.Strips {
			f := foundKit{Is: "led_strip", Name: short(s.Name, 60), About: fmt.Sprintf("An LED strip of %d LEDs on the controller “%s”.", s.LEDs, short(got.Name, 40)),
				path: "/api/lights/strips/add", send: object{"url": got.URL, "seg": s.Seg}}
			if s.Added {
				f.Not = "It is here already."
			}
			row(f)
		}
	} else if args.For == "led_strips" {
		return nil, mcp.Refusal("Give led_controller, the address of the WLED controller. Ask the person: it is not looked for by itself.")
	}

	if all || args.For == "cameras" {
		var here camerasHere
		if err := a.app(ctx, cameras, "GET", "/api/state", nil, &here); err != nil {
			miss("cameras", err)
		}
		has := func(driver, option, value string) string {
			for _, c := range here.Cameras {
				if v, _ := c.Options[option].(string); value != "" && c.Driver == driver && strings.EqualFold(v, value) {
					return "It is here already, as “" + short(c.Name, 60) + "”."
				}
			}
			return ""
		}
		var sony struct {
			Found []struct {
				Endpoint string `json:"endpoint"`
				Name     string `json:"name"`
			} `json:"found"`
		}
		if err := a.app(ctx, cameras, "GET", "/api/discover", nil, &sony); err != nil {
			miss("Sony cameras on the network", err)
		}
		for _, c := range sony.Found {
			row(foundKit{Is: "camera", Name: short(cmp.Or(c.Name, "Sony camera"), 60), About: "A Sony camera on the network, with its remote control switched on.", Not: has("sony_remote_api", "endpoint", c.Endpoint),
				path: "/api/cameras", send: object{"driver": "sony_remote_api", "options": object{"endpoint": c.Endpoint}}})
		}
		var dji struct {
			Found []struct {
				Name    string `json:"name"`
				Address string `json:"address"`
				Model   string `json:"model"`
				Note    string `json:"note"`
			} `json:"found"`
		}
		if err := a.app(ctx, cameras, "GET", "/api/discover?driver=dji_osmo", nil, &dji); err != nil {
			miss("action cameras over Bluetooth", err)
		}
		var wifi struct {
			Known []string `json:"remembered"`
		}
		if len(dji.Found) > 0 {
			a.app(ctx, cameras, "GET", "/api/wifi", nil, &wifi)
			known := []string{}
			for _, n := range wifi.Known {
				known = append(known, short(n, 40))
			}
			out["wifi_known_here"] = known
		}
		for _, c := range dji.Found {
			f := foundKit{Is: "camera", Name: short(cmp.Or(c.Name, c.Model, "Action camera"), 60), About: "An action camera, heard over Bluetooth", Ask: "wifi", Not: has("dji_osmo", "address", c.Address),
				path: "/api/cameras", send: object{"driver": "dji_osmo", "options": object{"address": c.Address}}}
			if c.Model != "" && c.Model != c.Name {
				f.About += ", a " + short(c.Model, 40)
			}
			switch {
			case c.Note == "asleep":
				f.About += ". It is asleep: adding it wakes it"
			case c.Note != "" && f.Not == "":
				f.Not = short(c.Note, 200)
			}
			f.About += "."
			if f.Not == "" && len(wifi.Known) == 0 {
				f.Not = "No Wi-Fi's password is known here yet, and it mustn't go through you. The person adds this one in Multicam, Cameras, Add camera, where they type it once. After that you can add others on that Wi-Fi."
			}
			row(f)
		}
		var web struct {
			Found []struct {
				Device string `json:"device"`
				Name   string `json:"name"`
				Used   string `json:"used"`
			} `json:"found"`
		}
		if err := a.app(ctx, cameras, "GET", "/api/discover?driver=webcam", nil, &web); err != nil {
			miss("webcams and USB cameras", err)
		}
		for _, c := range web.Found {
			f := foundKit{Is: "camera", Name: short(cmp.Or(c.Name, "Webcam"), 60), About: "A webcam or USB camera on this computer.", Not: has("webcam", "device", c.Device),
				path: "/api/cameras", send: object{"driver": "webcam", "options": object{"device": c.Device}}}
			if c.Used != "" && f.Not == "" {
				f.Not = "It is here already, as “" + short(c.Used, 60) + "”."
			}
			row(f)
		}
	}

	out["found"] = found
	if len(missed) > 0 {
		out["not_looked_for"] = missed
	}
	out["next"] = "Tell the person what turned up, in their words, and which they want. add_kit adds one, after their yes in Studio. " + kitByHand
	return out, nil
}

func (a asker) addKit(ctx context.Context, args struct {
	Found string `json:"found"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Blind *bool  `json:"is_a_blind"`
	Wifi  string `json:"wifi"`
}) (any, error) {
	f, ok := a.finds.get(args.Found, time.Now())
	if !ok {
		return nil, mcp.Refusal("Nothing was found under that id, or it was found more than half an hour ago. Use find_kit again.")
	}
	if f.Not != "" {
		return nil, mcp.Refusal(f.Not)
	}
	if err := a.quiet(ctx); err != nil {
		return nil, err
	}
	name := short(cmp.Or(args.Name, f.Name), 60)
	send := object{}
	for k, v := range f.send {
		send[k] = v
	}
	note := f.About
	switch f.Is {
	case "light":
		send["name"] = name
		if f.Ask == "kind" {
			if args.Kind != "white" && args.Kind != "colour" {
				return nil, mcp.Refusal("This light doesn't say what it can do. Ask the person whether it is white only, or white and colour, and give that as kind.")
			}
			send["kind"] = args.Kind
		}
		note += " Joining it takes up to a minute."
	case "home_assistant":
		if f.Ask == "blind" {
			if args.Blind == nil || !*args.Blind {
				return nil, mcp.Refusal("Home Assistant doesn't say what “" + f.Name + "” is. Ask the person whether it is a blind or a curtain. If it is, add it with is_a_blind true. A door, a gate or a garage door is never added.")
			}
			send["sure"] = true
		}
	case "camera":
		send["name"] = name
		if f.Ask == "wifi" {
			var wifi struct {
				Known []string `json:"remembered"`
			}
			if err := a.app(ctx, cameras, "GET", "/api/wifi", nil, &wifi); err != nil {
				return nil, err
			}
			at := slices.IndexFunc(wifi.Known, func(n string) bool { return strings.EqualFold(strings.TrimSpace(n), strings.TrimSpace(args.Wifi)) })
			if at < 0 {
				return nil, mcp.Refusal("Say which Wi-Fi the camera joins, as wifi: one whose password is known here (" + cmp.Or(short(strings.Join(wifi.Known, ", "), 200), "none yet") + "). For another, the person adds the camera in Multicam, Cameras, Add camera, where they type the password. It mustn't go through you.")
			}
			options := object{"network": wifi.Known[at]}
			for k, v := range send["options"].(object) {
				options[k] = v
			}
			send["options"] = options
			note += " It joins the Wi-Fi “" + short(wifi.Known[at], 40) + "”."
		}
	}
	what := map[string]string{"light": "light", "led_strip": "LED strip", "camera": "camera"}[f.Is]
	if what == "" {
		what = "device"
	}
	return a.wait("add kit "+strings.ToLower(strings.TrimSpace(args.Found)), "add the "+what+" “"+name+"”", note, func(ctx context.Context) (any, error) {
		var before kitHere
		if f.slow {
			a.app(ctx, cameras, "GET", "/api/lights", nil, &before)
		}
		var got struct {
			ID     string `json:"id"`
			Camera struct {
				ID string `json:"id"`
			} `json:"camera"`
		}
		err := a.app(ctx, cameras, "POST", f.path, send, &got)
		if err != nil && f.slow {
			got.ID, err = a.joined(ctx, before, name, err)
		}
		if err != nil {
			return nil, err
		}
		a.finds.drop(args.Found)
		id := cmp.Or(got.ID, got.Camera.ID)
		if f.Is == "home_assistant" && args.Name != "" && id != "" { // it comes under the name it has there
			for _, path := range []string{"/api/lights/", "/api/air/"} {
				if a.app(ctx, cameras, "PATCH", path+url.PathEscape(id), object{"name": name}, nil) == nil {
					break
				}
			}
		}
		out := object{"added": name, "is": f.Is, "id": id}
		if f.Is == "camera" {
			out["next"] = "camera_status says whether it has connected, which can take half a minute. arrange_room puts it on the map."
		} else {
			out["next"] = "studio_kit shows it. arrange_room puts it on the map, and set_lights or set_blinds_and_air sets it."
		}
		return out, nil
	})
}

// joined waits for a light that takes longer to join than an answer is waited for, and gives its id.
func (a asker) joined(ctx context.Context, before kitHere, name string, why error) (string, error) {
	if r, ok := why.(mcp.Refusal); !ok || !strings.HasSuffix(string(r), "didn't answer.") {
		return "", why
	}
	longer := mcp.Refusal("The light is taking longer than usual to join. Look at studio_kit in a minute: if it is there, it worked.")
	for range 40 {
		select {
		case <-ctx.Done():
			return "", longer
		case <-time.After(a.eachJoin()):
		}
		var now kitHere
		if err := a.app(ctx, cameras, "GET", "/api/lights", nil, &now); err != nil {
			continue
		}
		for _, l := range now.Lights {
			if !slices.ContainsFunc(before.Lights, func(b lightHere) bool { return b.ID == l.ID }) && l.Name == name {
				return l.ID, nil
			}
		}
		if now.Progress == nil {
			return "", mcp.Refusal("The light didn't join. Move it closer, check that it is on and free, then look again with find_kit.")
		}
	}
	return "", longer // every look found it still joining, or Multicam silent
}

func (a asker) eachJoin() time.Duration {
	if a.eachLook > 0 && a.eachLook < time.Second { // a test
		return a.eachLook
	}
	return 2 * time.Second
}

// theKit finds one thing that is here by its id, or by its name if only one has it.
func (a asker) theKit(ctx context.Context, is, id string) (name, path string, cam *struct{ Enabled, Recording, Connected bool }, err error) {
	same := func(a, b string) bool { return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) }
	type one struct{ id, name string }
	var all []one
	switch is {
	case "light", "blind_or_air":
		var here kitHere
		if err := a.app(ctx, cameras, "GET", "/api/lights", nil, &here); err != nil {
			return "", "", nil, err
		}
		path = "/api/lights/"
		for _, l := range here.Lights {
			if is == "light" {
				all = append(all, one{l.ID, l.Name})
			}
		}
		if is == "blind_or_air" {
			path = "/api/air/"
			for _, d := range here.Air {
				all = append(all, one{d.ID, d.Name})
			}
		}
	case "camera":
		var here camerasHere
		if err := a.app(ctx, cameras, "GET", "/api/state", nil, &here); err != nil {
			return "", "", nil, err
		}
		path = "/api/cameras/"
		for _, c := range here.Cameras {
			all = append(all, one{c.ID, c.Name})
			if c.ID == strings.TrimSpace(id) || cam == nil && same(c.Name, id) {
				cam = &struct{ Enabled, Recording, Connected bool }{c.Enabled, c.State.Recording, c.State.Connected}
			}
		}
	default:
		return "", "", nil, mcp.Refusal("Say whether it is a light, a blind_or_air or a camera.")
	}
	at := slices.IndexFunc(all, func(o one) bool { return o.id == strings.TrimSpace(id) })
	if at < 0 {
		named := []int{}
		for i, o := range all {
			if same(o.name, id) {
				named = append(named, i)
			}
		}
		if len(named) == 1 {
			at = named[0]
		}
	}
	if at < 0 {
		names := []string{}
		for _, o := range all {
			names = append(names, short(o.name, 40)+" ("+o.id+")")
		}
		return "", "", nil, mcp.Refusal("There is no such " + strings.ReplaceAll(is, "_", " ") + " here. There are: " + cmp.Or(short(strings.Join(names, ", "), 600), "none") + ".")
	}
	return all[at].name, path + url.PathEscape(all[at].id), cam, nil
}

func (a asker) changeKit(ctx context.Context, args struct {
	Is    string `json:"is"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	On    *bool  `json:"on"`
	Again bool   `json:"try_again"`
}) (any, error) {
	was, path, cam, err := a.theKit(ctx, args.Is, args.ID)
	if err != nil {
		return nil, err
	}
	name := short(args.Name, 60)
	if name == "" && args.On == nil && !args.Again {
		return nil, mcp.Refusal("Say what to change: name, on or try_again.")
	}
	if args.On != nil && args.Is != "camera" {
		return nil, mcp.Refusal("on is for a camera. set_lights switches a light, and set_blinds_and_air a fan or the air conditioning.")
	}
	if args.Again && args.Is == "blind_or_air" {
		return nil, mcp.Refusal("try_again is for a light or a camera. Home Assistant looks after this one: studio_kit says whether it can be reached.")
	}
	off := args.On != nil && !*args.On
	if off && args.Again {
		return nil, mcp.Refusal("Either switch it off or try it again, not both.")
	}
	if args.Is == "camera" && (off || args.Again) {
		if err := a.quiet(ctx); err != nil {
			return nil, err
		}
		if cam != nil && cam.Recording {
			return nil, mcp.Refusal("“" + short(was, 60) + "” is recording. Wait until that's over.")
		}
	}
	out, what := object{"is": args.Is}, []string{}
	if name != "" {
		send := object{"name": name}
		if err = a.app(ctx, cameras, "PATCH", path, send, nil); err != nil {
			return a.did("Rename “"+short(was, 60)+"”", nil, err)
		}
		out["name"], out["was"] = name, was
		what = append(what, "Rename “"+short(was, 60)+"” to “"+name+"”")
		was = name
	}
	switch {
	case args.Is == "camera" && (args.On != nil || args.Again):
		enabled := path + "/enabled"
		if args.Again && cam != nil && cam.Enabled {
			if err := a.app(ctx, cameras, "POST", enabled, object{"on": false}, nil); err != nil {
				return a.did("Try the camera “"+short(was, 60)+"” again", nil, err)
			}
		}
		if err := a.app(ctx, cameras, "POST", enabled, object{"on": !off}, nil); err != nil {
			return a.did("Switch the camera “"+short(was, 60)+"” on or off", nil, err)
		}
		out["on"] = !off
		switch {
		case off:
			what = append(what, "Leave the camera “"+short(was, 60)+"” be")
		case args.Again:
			what = append(what, "Try the camera “"+short(was, 60)+"” again")
		default:
			what = append(what, "Use the camera “"+short(was, 60)+"”")
		}
		if !off {
			out["next"] = "It is being connected to, which can take half a minute: camera_status says how it went. If it stays unconnected, the camera or its relay box is off, asleep or out of reach, and nothing here can wake it. Tell the person to switch it on."
		}
	case args.Is == "light" && args.Again:
		if err := a.app(ctx, cameras, "POST", "/api/lights/check", object{}, nil); err != nil {
			return a.did("Ask the lights whether they answer", nil, err)
		}
		var here kitHere
		if err := a.app(ctx, cameras, "GET", "/api/lights", nil, &here); err != nil {
			return nil, err
		}
		for _, l := range here.Lights {
			if path == "/api/lights/"+url.PathEscape(l.ID) {
				out["answers"] = l.Status != "away"
				if l.Status == "away" {
					out["problem"] = short(l.Problem, 200)
					out["next"] = "It doesn't answer. Check that it is on and near. If it was reset or paired with another app, remove_kit with gone_for_good forgets it here, and find_kit and add_kit add it again."
				}
			}
		}
		what = append(what, "Ask the light “"+short(was, 60)+"” whether it answers")
	}
	return a.did(strings.Join(what, ", then "), out, nil)
}

func (a asker) removeKit(ctx context.Context, args struct {
	Is   string `json:"is"`
	ID   string `json:"id"`
	Gone bool   `json:"gone_for_good"`
}) (any, error) {
	name, path, cam, err := a.theKit(ctx, args.Is, args.ID)
	if err != nil {
		return nil, err
	}
	if err := a.quiet(ctx); err != nil {
		return nil, err
	}
	if cam != nil && cam.Recording {
		return nil, mcp.Refusal("“" + short(name, 60) + "” is recording. Wait until that's over.")
	}
	what, note := "light", "It can't be undone, but it can be added again. Looks and scenes that used it no longer set it."
	switch args.Is {
	case "blind_or_air":
		what, note = "device", "It stays in Home Assistant as it is, and can be added again."
	case "camera":
		what, note = "camera", "It can't be undone, but it can be added again. What it filmed stays."
	case "light":
		if args.Gone {
			path += "?force=1"
			note = "It is forgotten here without telling the light, for one that was reset or is gone. " + note
		}
	}
	return a.wait("remove kit "+path, "remove the "+what+" “"+short(name, 60)+"” from the studio", note, func(ctx context.Context) (any, error) {
		if err := a.app(ctx, cameras, "DELETE", path, nil, nil); err != nil {
			if !args.Gone && args.Is == "light" {
				if r, ok := err.(mcp.Refusal); ok {
					return nil, mcp.Refusal(string(r) + " If the light was reset or is gone for good, remove_kit with gone_for_good true forgets it here.")
				}
			}
			return nil, err
		}
		return object{"removed": name, "is": args.Is}, nil
	})
}
