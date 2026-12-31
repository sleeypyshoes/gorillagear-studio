package hub

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
)

// The lights, the live camera and the scenes for an AI: what Multicam's own buttons do. Moving one gimbal or slider by itself is left
// to a person beside it; stopping everything that moves is not.

func (h *Hub) kitReads() []mcp.Tool {
	return []mcp.Tool{
		{Name: "studio_kit", Title: "See the lights and scenes", Reads: true,
			Description: "The lights with how each is set and, for one whose effects is true (an LED strip or an LED tube), its effect, and a strip's LEDs; where each light is; the animation that is on and the saved ones; the saved looks, the scenes (lights, gimbals, sliders and live camera saved together), the saved camera moves, and the gimbals and sliders there are. Also the blinds, fans and air conditioners the person added on the Room page (blinds_and_air), with how each is now and what it can do.",
			Do:          plainTool(h.toolKit)},
		{Name: "light_effects", Title: "See what effects a light has", Required: []string{"light"}, Reads: true,
			Description: "The effects an LED strip or an LED tube offers, with what each of its settings is called there and which of its colours and whether a palette count, and the palettes. A tube also says which flash: tell the person before you use one of those, as flashing can harm some people. Only for a light with a strip, or whose effects is true, in studio_kit.",
			Input:       object{"light": text("The light's id, from studio_kit")}, Do: withArgs(h.lightEffects)},
		{Name: "studio_room", Title: "See the room", Reads: true,
			Description: "The map of the room on the Room page: each room's size, and every light, LED strip, camera and person in it, with where it is, where it points, how wide it reaches, its group, and for a light what it does there in words. Also the areas people work in, such as the desk, with the lights that light each and the cameras that see it, and which one the presenter is at. " + roomWords + " room_3d is the 3D room that the room shown now is, if any: its furniture, and its plan, which is every light, camera and person as somebody planned them in the 3D room builder. In the plan, real is the id of the real thing that one is, and off_by is how many metres it still is from its planned spot. To put things where the plan has them, tell the person where each goes, by the furniture and the walls, and change the map with arrange_room once they say it's there. A thing whose placed is false hasn't been put where it really is, so ask the person or change it with arrange_room.",
			Do:          plainTool(h.theRoom)},
		{Name: "planned_shot", Title: "See a shot as it was planned", Required: []string{"planned"}, Reads: true,
			Description: "What a camera of the 3D room's plan would see, as the 3D room draws it, to line the real camera up with. Look through the real one with look_at_cameras and say in plain words what to change: which way to turn it, up or down, nearer or further, or another lens.",
			Input:       object{"planned": text("The camera's planned, from the plan in studio_room, such as camera:Wide")}, Do: withArgs(h.plannedShot)},
		{Name: "check_room", Title: "Check the room against the cameras", Reads: true,
			Description: "What each real camera would see if the map of the room were right, drawn by the 3D room open on the Room page, to hold against what the cameras really see (look_at_cameras). For finding what stands somewhere other than the map has it. The person has to have the 3D room open. Never during a take.",
			Do:          plainTool(h.checkRoom)},
		{Name: "suggest_moves", Title: "Show where things seem to be", Required: []string{"moves"}, Reads: true,
			Description: "Show the person, faint in the 3D room, where you think things really stand, after check_room and look_at_cameras. It changes nothing: they take or leave each one there. Each call replaces what was shown before, and an empty list clears it. To change the map yourself when they ask you to, use arrange_room.",
			Input: object{"moves": object{"type": "array", "items": object{"type": "object", "required": []string{"thing"}, "properties": object{
				"thing": text("Its id, from studio_room"), "x": number("Metres from the left wall"), "y": number("Metres from the back wall"), "z": number("Metres up from the floor"), "yaw": number("0 to 360"), "tilt": number("-90 to 90"),
				"why": text("In a few plain words, what you saw, such as: in the wide shot it is left of the sofa")}}}}, Do: withArgs(h.suggestMoves)},
		{Name: "room_photos", Title: "Look at the photos of the room", Reads: true,
			Description: "The photos of a room that the person added on the Room page, so that its map can be worked out from them. When they ask you to set up their room: read studio_room, whose about is what they said in words about that room, look at these, then place everything with arrange_room. Say what you had to guess, as a photo doesn't give sizes, and ask for the width, depth and height of the room if they aren't set.",
			Input:       object{"room": text("The room's id, from studio_room. Leave it out for the one shown now")}, Do: withArgs(h.roomPhotos)},
	}
}

const roomWords = "In metres: x from the left wall, y from the back wall towards the front, z up from the floor. yaw is where it points as seen from above: 0 the back wall, 90 the right wall, 180 the front, 270 the left. tilt is up from level, below 0 is down."

func (a asker) kitTools() []mcp.Tool {
	return []mcp.Tool{
		{Name: "set_lights", Title: "Set the lights",
			Description: "Switch one light or all of them on or off, set how bright or warm one is, what effect an LED strip or tube plays and how, or use a saved look. An effect's name, palette and what its settings mean come from light_effects. For several lights moving together, use animate_lights. lights_back undoes it. If they should change while somebody reads a script, set light_cues before the read: don't watch the lines and switch them by hand.",
			Input: object{"light": text("A light's id, from studio_kit. Leave it out for all of them, which can only be switched on or off"), "on": yesNo("true is on"),
				"brightness": number("Per cent"), "kelvin": number("Colour temperature, such as 5600. Lower is warmer"), "hue": number("0 to 360, for a coloured light"), "saturation": number("Per cent"),
				"effect": text("LED strips and tubes only: an effect by its name. Solid is none"), "speed": number("The effect's, per cent"), "intensity": number("The effect's, per cent"), "palette": text("The effect's colours, by the palette's name"),
				"colours": colourList("The effect's second and third colour. The first is the light's own"), "reverse": yesNo("true: the effect runs the other way"), "mirror": yesNo("true: the same from both ends"), "freeze": yesNo("true: it holds still"),
				"sound": yesNo("Whether the strip's controller listens to sound, for every strip on it. It needs a microphone there"),
				"more":  object{"type": "object", "description": "The rest of the effect: c1, c2 and c3 in per cent and o1, o2 and o3 true or false, as light_effects names them; grouping and spacing in LEDs"},
				"look":  text("Or a saved look's id, by itself"), "seconds": number("With look: how long it takes to come, up to 60. Leave it out for at once"),
				"others_off": yesNo("With light or look, true: every light that isn't that one, or isn't in the look, goes off. From Multicam 0.44.0"),
				"flash":      yesNo("Or true, by itself: one burst of white on the lights that are on, then back to how they were. Multicam allows one a second, as quick flashing can harm people with epilepsy")}, Do: withArgs(a.setLights)},
		{Name: "light_cues", Title: "Set light cues in a script", Required: []string{"filename"},
			Description: "Before a read, set what the lights do at given words of a saved script: a saved look, a plain colour or an animation, at once or fading in, or one flash. The prompter does each by itself as the reader gets to the words, and again when a line is read again, so you needn't watch. Use it whenever the person wants the lights to change during a script. A look counts for all the words after it, so give the first one with no before. A colour or an animation for one light, such as purple on Shelf strip, stands on the look before it. When the read is stopped, part way or at its end, the lights go back to how they were before the first cue, once the cameras have stopped (PiPrompter 0.46.0 and Multicam 0.46.0 or newer), so a look that should stay on afterwards is set with set_lights, not with a cue. The cues are marks in the script that are never read aloud, and undo_delete takes them out again. Refused while somebody is reading. It needs PiPrompter 0.38.0 and Multicam 0.39.0 or newer.",
			Input: object{"filename": text("From list_scripts. Only one whose source is saved"),
				"cues": object{"type": "array", "description": "In any order", "items": object{"type": "object", "properties": object{
					"before":  text("The words it comes at, as they are in the script: as many as it takes to be the only place. Leave it out for the start of the script"),
					"look":    text("A saved look's name or id, from studio_kit. Or in words: a colour (blue, hot pink, #ff8800), a white (warm white, 3200K), how bright (40%, or blue, 40%), off, an animation with colours if you like (breathe, red and blue; flicker; travelling glow; flowing colours; swap colours; take turns; or a saved one's name), or a strip's own effect (Candle). Without more it is for the lights that are on. Add which lights to say otherwise: purple on Shelf strip and Desk lamp. These need the Multicam after 0.41.0"),
					"seconds": number("With look: how long it takes to come, up to 60. Leave it out for at once"),
					"flash":   yesNo("Or true: one burst of white, then back. No more than one a second")}}},
				"clear": yesNo("true: take out the light cues that are in the script first")}, Do: withArgs(a.lightCues)},
		{Name: "animate_lights", Title: "Move the lights together",
			Description: "One animation for several lights at once, strips and ordinary lamps alike, along the plan of where they are (places in studio_kit). Give a motion, or your own frames. Keep it slow and gentle unless the person asks otherwise: it is behind somebody on camera. Lamps follow about once a second, so anything quicker only shows on strips; pictures in studio_kit is how many a second the strips really get. Two glows in opposite directions are motion glow with both, which is smoother than frames. It plays until it is stopped. Show it, ask how it looks, then change it, and save it by name once they like it. Looks and scenes that are saved meanwhile have it in them.",
			Input: object{"motion": pick("flicker: like candles in one draught; glow: a glow passes from light to light; wave: colours drift along them; swap: they pass their colours on; seesaw: one dims as another brightens; breathe: all up and down; frames: your own", "flicker", "glow", "wave", "swap", "seesaw", "breathe", "frames"),
				"lights":  object{"type": "array", "items": object{"type": "string"}, "description": "The ids of the lights that take part. Leave it out for every light that is on. Smart plugs can't"},
				"seconds": number("How long once round takes, 1 to 600. For flicker, higher is calmer"), "depth": number("How much they change, 1 to 100 per cent"), "width": number("How wide a glow is, 5 to 100 per cent of the plan"),
				"colours": colourList("Up to 8. Leave it out for each light's own"), "direction": pick("Along the plan", "across", "down", "out"), "back": yesNo("glow only. true: there and back, false: round and round"),
				"both": yesNo("glow only. true: a second glow goes the other way. colours are then the first glow's, the second's, and what is between them"),
				"frames": object{"type": "array", "description": "For motion frames: each fades into the next over its seconds, and the last into the first", "items": object{"type": "object", "properties": object{
					"seconds": number("How long the fade to the next takes"),
					"lights":  object{"type": "object", "description": "By light id, or * for the rest: a list of colours such as #ff8800. One for a lamp. On a strip several are spread from its first LED to its last, up to one for each LED"}}}},
				"change": yesNo("true: only change what you give in the one that is on"), "saved": text("Or play a saved one: its id, by itself"), "stop": yesNo("Or true: stop it. The lights go back to their own colours and effects")}, Do: withArgs(a.animateLights)},
		{Name: "save_animation", Title: "Save the animation", Required: []string{"name"},
			Description: "Save the animation that is on by a name.",
			Input:       object{"name": text("What to call it"), "replace": yesNo("true: in place of the one of that name, which can't be brought back. Only when the person says so")}, Do: withArgs(a.saveAnimation)},
		{Name: "arrange_lights", Title: "Say where a light is", Required: []string{"light"},
			Description: "Put a light on the plan of the room, or correct which LEDs a strip begins and ends at. The plan is as seen from the front: x from 0, left, to 1, right, and y from 0, the top, to 1. Animations move along it. From Multicam 0.44.0, arrange_room does this in metres, with where a light points too.",
			Input: object{"light": text("The light's id"), "place": object{"type": "array", "items": object{"type": "number"}, "description": "[x, y], or for a strip [x, y, x, y] from its first LED to its last"},
				"first_led": whole("With last_led: where the strip begins in the whole row, from 1"), "last_led": whole("Where it ends")}, Do: withArgs(a.arrangeLights)},
		{Name: "arrange_room", Title: "Change the map of the room",
			Description: "Change the map on the Room page, in one go: where things are and point, the rooms and their sizes, who and what is in them, and the groups and their order. studio_room gives the ids and how it is now. " + roomWords + " It only changes the map: it never moves or switches the real light or camera, so when the person should move one, say so. If any part is wrong nothing is changed. back undoes the last change to the map.",
			Input: object{
				"things": object{"type": "array", "description": "The things to change, each with only what changes", "items": object{"type": "object", "required": []string{"thing"}, "properties": object{
					"thing": text("Its id, from studio_room"), "x": number("Metres from the left wall"), "y": number("Metres from the back wall"), "z": number("Metres up from the floor"),
					"yaw": number("0 to 360"), "tilt": number("-90 to 90"), "spread": number("How wide it lights or sees, in degrees"), "length": number("An LED strip's, in metres"),
					"point_at": text("The id of something to turn it towards, such as a person, in place of yaw and tilt"), "worn_by": text("For a camera: the id of the person who wears it. Empty takes it off"),
					"room": text("The id of the room it is in"), "group": text("The id of its group"), "name": text("A new name, for a person or a camera that was added here"),
					"drawn_as": pick("What a light looks like", "light", "softbox", "lamp", "ceiling"), "on_the_map": yesNo("false hides it on the map. It keeps its card")}}},
				"add":       object{"type": "object", "description": "Something new, by its name. Its id comes back as made", "properties": object{"room": text("A room's name"), "person": text("A person's name"), "camera": text("The name of a camera that isn't connected"), "group": text("A group's name"), "area": text("A place in the room shown now, such as Desk. Then give it its place with area")}},
				"area":      object{"type": "object", "description": "Change an area, with only what changes. x and y are its corner nearest the left and the back wall", "required": []string{"id"}, "properties": object{"id": text("Its id"), "name": text("Its name"), "x": number("Metres from the left wall"), "y": number("Metres from the back wall"), "w": number("Width in metres"), "d": number("Depth in metres"), "look": text("The id of a look that comes on there. Empty: the lights that light it"), "scene": text("Or the id of a scene")}},
				"room":      object{"type": "object", "description": "Name or measure a room, with only what changes", "properties": object{"id": text("Its id. Left out: the one shown now"), "name": text("Its name"), "about": text("Where things are, in the person's own words. Only what they said"), "w": number("Width in metres"), "d": number("Depth in metres"), "h": number("Height in metres")}},
				"matches":   object{"type": "array", "description": "Which real thing is which in the plan of the 3D room shown now. What was said before of the others stays", "items": object{"type": "object", "required": []string{"planned", "thing"}, "properties": object{"planned": text("Its planned, from studio_room"), "thing": text("The real one's id. Empty: it isn't here today")}}},
				"show_room": text("The id of the room to show"),
				"group":     object{"type": "object", "description": "Another name for a group", "required": []string{"id", "name"}, "properties": object{"id": text("Its id"), "name": text("Its new name")}},
				"order":     object{"type": "array", "items": object{"type": "string"}, "description": "The ids of things in the order their cards go"},
				"remove":    text("The id of a room, area, person, group or camera that was added here. Lights and connected cameras stay"),
				"back":      yesNo("true, by itself: put the map back as it was before the last change")}, Do: withArgs(a.arrangeRoom)},
		{Name: "go_to_area", Title: "Go to a place in the room", Required: []string{"area"},
			Description: "For when the person says they are somewhere else in the room now, such as \"we're at the table\". The lights that light that area come on, the ones that were only for the last place go off, and with live switching on, a camera that sees it goes live. An area with a look or a scene of its own gets that. It can be done during a take.",
			Input:       object{"area": text("The area's id or its name, from studio_room")}, Do: withArgs(a.goToArea)},
		{Name: "set_blinds_and_air", Title: "Set a blind, a fan or the air conditioning", Required: []string{"device"},
			Description: "Open or close a blind, or switch a fan or an air conditioner and set it. Only the ones in blinds_and_air of studio_kit, which the person added on the Room page; can there says what each one is able to do. Only when the person asks for it: it moves at once, also while a camera records, when a blind's motor may be heard and the light changes. It can take a blind a minute to get there: studio_kit shows moving and, if it never arrived, problem. lights_back puts it back with the lights. From Multicam 0.44.0.",
			Input: object{"device": text("Its id or its name, from blinds_and_air in studio_kit"),
				"open": number("A blind: how far open in per cent, 0 closed and 100 open. One that only opens and closes takes 0 or 100"), "stop": yesNo("A blind, true by itself: stop it where it is"),
				"on": yesNo("A fan or air conditioner: true is on"), "speed": number("A fan: 1 to 100 per cent"),
				"mode": text("An air conditioner: one of its modes, from can"), "temp": number("An air conditioner: the temperature to aim for, within the range in can")}, Do: withArgs(a.setAir)},
		{Name: "lights_back", Title: "Put the lights back",
			Description: "Set the lights as they were before the last change to them, whoever made it. Again goes back one more, up to 20.",
			Do:          withArgs(func(ctx context.Context, _ struct{}) (any, error) { return a.lightsBack(ctx) })},
		{Name: "go_to_scene", Title: "Go to a scene", Required: []string{"scene"}, Risky: true,
			Description: "Set the studio up as a saved scene. Only when the person asks for it: gimbals and sliders in it move. If a live camera would have to move, it is refused and the person chooses in Cameras.",
			Input:       object{"scene": text("The scene's id, from studio_kit")}, Do: withArgs(a.goToScene)},
		{Name: "play_move", Title: "Play a camera move", Required: []string{"move"}, Risky: true,
			Description: "Play a saved move of the gimbals and sliders, once. It moves real kit, so only when the person asks for it.",
			Input:       object{"move": text("The move's id, from studio_kit")}, Do: withArgs(a.playMove)},
		{Name: "save_setup", Title: "Save the lights or the whole scene", Required: []string{"name", "as"},
			Description: "Save how the studio is now under a new name: a look is the lights alone; a scene is the lights, where the gimbals and sliders are, and the live camera. It never replaces one that is there. Blinds, fans and air conditioners are only in it when you name them in with, and only name the ones the person asks for.",
			Input: object{"name": text("What to call it"), "as": pick("What to save", "look", "scene"),
				"with": object{"type": "array", "items": object{"type": "string"}, "description": "The ids of the blinds, fans and air conditioners to save in it as they are now, from blinds_and_air in studio_kit. From Multicam 0.44.0"}}, Do: withArgs(a.saveSetup)},
		{Name: "stop_moving", Title: "Stop everything that moves",
			Description: "Stop every gimbal and slider at once.",
			Do:          withArgs(func(ctx context.Context, _ struct{}) (any, error) { return a.stopMoving(ctx) })},
		{Name: "switch_camera", Title: "Choose the live camera",
			Description: "Make a camera the live one, or turn live switching, or its choosing by itself, on or off. In an online interview the guest sees the live camera, and every camera goes on recording its own file.",
			Input: object{"camera": text("The camera's id, from camera_status"), "live_switching": yesNo("true switches it on"),
				"automatic": yesNo("true: Multicam chooses the camera by itself")}, Do: withArgs(a.switchCamera)},
		{Name: "set_camera", Title: "Change a camera's setting", Required: []string{"camera", "setting", "value"},
			Description: "Change one setting of a camera, such as its ISO, shutter, white balance, picture profile or focus. camera_status shows the settings each has, with the choices. For a white balance temperature, set kelvin to a number such as 5600: it turns the white balance to Kelvin too. Changing the picture profile, gamma (pp_gamma) or colour mode (pp_colour_mode) changes how the film is recorded, so only when the person asks, and not between takes that have to match. Look at camera_status afterwards to see what the camera really took.",
			Input:       object{"camera": text("The camera's id"), "setting": text("The setting's name, as camera_status gives it, such as iso, kelvin or picture_profile"), "value": text("One of its choices, or a number in its range")}, Do: withArgs(a.setCamera)},
		{Name: "mark_moment", Title: "Mark this moment",
			Description: "Leave a mark in what is being recorded now, for something that went wrong or is worth finding in the edit.",
			Do:          withArgs(func(ctx context.Context, _ struct{}) (any, error) { return a.markMoment(ctx) })},
	}
}

func (h *Hub) toolKit(ctx context.Context) (any, error) {
	// Only these: a device's own options can hold its address and password.
	var lights struct {
		Lights []object `json:"lights"`
		Looks  []object `json:"looks"`
		// From 0.36.0
		Animations []object `json:"animations"`
		Animation  object   `json:"animation"`
		Places     object   `json:"places"`
		Back       int      `json:"back"`
		Pictures   any      `json:"pictures"` // from 0.39.0
		Air        []object `json:"air"`      // from 0.44.0
	}
	var scenes struct {
		Scenes []object `json:"scenes"`
	}
	var kit struct {
		Devices []object `json:"devices"`
		Moves   []object `json:"moves"`
	}
	if err := h.app(ctx, cameras, "GET", "/api/lights", nil, &lights); err != nil {
		return nil, err
	}
	h.app(ctx, cameras, "GET", "/api/scenes", nil, &scenes)
	h.app(ctx, cameras, "GET", "/api/kit", nil, &kit)
	only := func(list []object, names ...string) []object {
		out := []object{}
		for _, x := range list {
			o := object{}
			for _, n := range names {
				if v, ok := x[n]; ok {
					o[n] = v
				}
			}
			out = append(out, o)
		}
		return out
	}
	list := only(scenes.Scenes, "id", "name", "project")
	for i, s := range scenes.Scenes {
		list[i]["moves_kit"] = s["places"] != nil
	}
	return object{"lights": only(lights.Lights, "id", "name", "kind", "state", "status", "problem", "kelvin_range", "strip", "effects"),
		"animation": lights.Animation, "animations": only(lights.Animations, "id", "name", "motion"), "places": lights.Places, "can_put_back": lights.Back, "pictures": lights.Pictures,
		"blinds_and_air": only(lights.Air, "id", "name", "kind", "state", "can", "moving", "problem", "warm"),
		"looks":          only(lights.Looks, "id", "name", "project"), "scenes": list, "moves": only(kit.Moves, "id", "name", "playing", "problem"), "moving_kit": only(kit.Devices, "id", "name", "device", "status", "problem")}, nil
}

func (a asker) setLights(ctx context.Context, args struct {
	Light      string   `json:"light"`
	Look       string   `json:"look"`
	Seconds    *float64 `json:"seconds"`
	Flash      bool     `json:"flash"`
	Others     bool     `json:"others_off"`
	On         *bool    `json:"on"`
	Brightness *float64 `json:"brightness"`
	Kelvin     *float64 `json:"kelvin"`
	Hue        *float64 `json:"hue"`
	Saturation *float64 `json:"saturation"`
	Effect     *string  `json:"effect"`
	Speed      *float64 `json:"speed"`
	Intensity  *float64 `json:"intensity"`
	Palette    *string  `json:"palette"`
	Colours    []string `json:"colours"`
	Reverse    *bool    `json:"reverse"`
	Mirror     *bool    `json:"mirror"`
	Freeze     *bool    `json:"freeze"`
	Sound      *bool    `json:"sound"`
	More       object   `json:"more"`
}) (any, error) {
	send, effect := object{}, object{}
	for name, v := range args.More {
		if !slices.Contains([]string{"c1", "c2", "c3", "o1", "o2", "o3", "grouping", "spacing"}, name) {
			return nil, mcp.Refusal("more only takes c1, c2, c3, o1, o2, o3, grouping and spacing.")
		}
		effect[name] = v
	}
	give(effect, "name", args.Effect)
	give(effect, "speed", args.Speed)
	give(effect, "intensity", args.Intensity)
	give(effect, "palette", args.Palette)
	give(effect, "reverse", args.Reverse)
	give(effect, "mirror", args.Mirror)
	give(effect, "freeze", args.Freeze)
	give(effect, "sound", args.Sound)
	if len(args.Colours) > 0 {
		effect["colours"] = args.Colours
	}
	if len(effect) > 0 {
		send["effect"] = effect
	}
	for name, v := range map[string]*float64{"brightness": args.Brightness, "kelvin": args.Kelvin, "hue": args.Hue, "saturation": args.Saturation} {
		if v != nil {
			send[name] = *v
		}
	}
	path, what := "", "Set a light"
	if args.Others {
		if args.Flash || (args.Light == "") == (args.Look == "") || args.On != nil && !*args.On {
			return nil, mcp.Refusal("others_off goes with one light that is to be on, or with a look.")
		}
		if err := a.app(ctx, cameras, "GET", "/api/room", nil, nil); err != nil { // an older Multicam would leave them on and not say so
			return nil, err
		}
	}
	switch {
	case args.Flash:
		if args.Light != "" || args.Look != "" || args.Seconds != nil || args.On != nil || len(send) > 0 {
			return nil, mcp.Refusal("Flash by itself: it goes to all the lights that are on.")
		}
		send["flash"], path, what = true, "/api/lights/cue", "Flash the lights once"
	case args.Seconds != nil && args.Look == "":
		return nil, mcp.Refusal("seconds goes with a look.")
	case args.Look != "":
		if args.Light != "" || args.On != nil || len(send) > 0 {
			return nil, mcp.Refusal("Use a look by itself.")
		}
		path, what = "/api/looks/"+url.PathEscape(args.Look)+"/use", "Use a look for the lights"
		give(send, "seconds", args.Seconds)
		if args.Others {
			send["only"] = true
		}
	case args.Light != "":
		if args.Hue != nil || args.Saturation != nil {
			send["mode"] = "colour"
		} else if args.Kelvin != nil {
			send["mode"] = "white"
		}
		if args.On != nil {
			send["on"] = *args.On
		}
		if args.Others {
			if err := a.app(ctx, cameras, "POST", "/api/lights/all", object{"only": []string{args.Light}}, nil); err != nil {
				return a.did("Switch every light off but one", object{"set": false}, err)
			}
			send["on"] = true
		}
		if len(send) == 0 {
			return nil, mcp.Refusal("Say how to set it.")
		}
		path = "/api/lights/" + url.PathEscape(args.Light) + "/state"
	case args.On != nil && len(send) == 0:
		send["on"], path, what = *args.On, "/api/lights/all", "Switch every light off"
		if *args.On {
			what = "Switch every light on"
		}
	default:
		return nil, mcp.Refusal("Say which light. All of them together can only be switched on or off.")
	}
	err := a.app(ctx, cameras, "POST", path, send, nil)
	return a.did(what, object{"asked": err == nil, "next": "studio_kit shows how they are now."}, err)
}

// give puts a value in what is sent, if there is one.
func give[T any](o object, name string, v *T) {
	if v != nil {
		o[name] = *v
	}
}

func colourList(what string) object {
	return object{"type": "array", "items": object{"type": "string"}, "description": what + ", such as #ff8800"}
}

func (h *Hub) lightEffects(ctx context.Context, args struct {
	Light string `json:"light"`
}) (any, error) {
	var got object
	err := h.app(ctx, cameras, "GET", "/api/lights/"+url.PathEscape(args.Light)+"/effects", nil, &got)
	return got, err
}

func (a asker) animateLights(ctx context.Context, args struct {
	Motion    *string  `json:"motion"`
	Lights    []string `json:"lights"`
	Seconds   *float64 `json:"seconds"`
	Depth     *float64 `json:"depth"`
	Width     *float64 `json:"width"`
	Colours   []string `json:"colours"`
	Direction *string  `json:"direction"`
	Back      *bool    `json:"back"`
	Both      *bool    `json:"both"`
	Frames    []object `json:"frames"`
	Change    bool     `json:"change"`
	Saved     string   `json:"saved"`
	Stop      bool     `json:"stop"`
}) (any, error) {
	send := object{}
	give(send, "motion", args.Motion)
	give(send, "seconds", args.Seconds)
	give(send, "depth", args.Depth)
	give(send, "width", args.Width)
	give(send, "direction", args.Direction)
	give(send, "back", args.Back)
	give(send, "both", args.Both)
	if args.Lights != nil {
		send["lights"] = args.Lights
	}
	if args.Colours != nil { // an empty list is each light's own
		send["colours"] = args.Colours
	}
	if args.Frames != nil {
		send["frames"] = args.Frames
	}
	path, what := "/api/lights/animate", "Move the lights together"
	switch {
	case args.Stop && (args.Saved != "" || args.Change || len(send) > 0), args.Saved != "" && (args.Change || len(send) > 0):
		return nil, mcp.Refusal("Stop it, play a saved one, or say how it moves: one at a time.")
	case args.Stop:
		path, what = "/api/lights/still", "Stop the lights moving"
	case args.Saved != "":
		path = "/api/animations/" + url.PathEscape(args.Saved) + "/use"
	case len(send) == 0:
		return nil, mcp.Refusal("Say how the lights should move.")
	case args.Change:
		send["change"] = true
	case args.Motion == nil:
		return nil, mcp.Refusal("Say which motion, or change: true for the one that is on.")
	}
	err := a.app(ctx, cameras, "POST", path, send, nil)
	return a.did(what, object{"asked": err == nil, "next": "studio_kit shows the animation that is on, with all its settings."}, err)
}

func (a asker) saveAnimation(ctx context.Context, args struct {
	Name    string `json:"name"`
	Replace bool   `json:"replace"`
}) (any, error) {
	var got struct {
		ID string `json:"id"`
	}
	err := a.app(ctx, cameras, "POST", "/api/animations", object{"name": args.Name, "replace": args.Replace}, &got)
	return a.did("Save an animation of the lights", object{"id": got.ID}, err)
}

func (a asker) arrangeLights(ctx context.Context, args struct {
	Light string    `json:"light"`
	Place []float64 `json:"place"`
	First *int      `json:"first_led"`
	Last  *int      `json:"last_led"`
}) (any, error) {
	if (args.First == nil) != (args.Last == nil) || args.Place == nil && args.First == nil {
		return nil, mcp.Refusal("Say where the light is, or both the first and the last LED of the strip.")
	}
	if args.First != nil {
		if err := a.app(ctx, cameras, "POST", "/api/lights/"+url.PathEscape(args.Light)+"/strip", object{"first": *args.First, "last": *args.Last}, nil); err != nil || args.Place == nil {
			return a.did("Set where an LED strip begins and ends", object{"set": err == nil}, err)
		}
	}
	err := a.app(ctx, cameras, "PUT", "/api/lights/places", object{args.Light: args.Place}, nil)
	return a.did("Say where a light is", object{"set": err == nil}, err)
}

// theRoom is the map of the room as it is now.
func (h *Hub) theRoom(ctx context.Context) (any, error) {
	var room struct {
		Rooms  []object `json:"rooms"`
		Now    string   `json:"now"`
		Groups []object `json:"groups"`
		Things []object `json:"things"`
		Areas  []object `json:"areas"`
		At     string   `json:"at"`
		Back   any      `json:"back"`
	}
	if err := h.app(ctx, cameras, "GET", "/api/room", nil, &room); err != nil {
		return nil, err
	}
	return object{"rooms": room.Rooms, "shown_now": room.Now, "groups": room.Groups, "things": room.Things, "areas": room.Areas, "at": room.At, "can_put_back": room.Back,
		"room_3d": h.roomTold(roomShown(room.Rooms, room.Now), room.Things)}, nil
}

func (h *Hub) roomPhotos(ctx context.Context, args struct {
	Room string `json:"room"`
}) (any, error) {
	var got struct {
		Now   string `json:"now"`
		Rooms []struct {
			ID     string   `json:"id"`
			Name   string   `json:"name"`
			About  string   `json:"about"`
			Photos []string `json:"photos"`
		} `json:"rooms"`
	}
	if err := h.app(ctx, cameras, "GET", "/api/room", nil, &got); err != nil {
		return nil, err
	}
	for _, r := range got.Rooms {
		if r.ID != cmp.Or(args.Room, got.Now) {
			continue
		}
		out, size, left := mcp.Pictures{}, 0, 0
		for i, id := range r.Photos {
			var picture string
			if err := h.app(ctx, cameras, "GET", "/api/room/photos/"+url.PathEscape(id)+".jpg", nil, &picture); err != nil || !strings.HasPrefix(picture, "\xff\xd8") || len(picture) > mostPicture || size+len(picture) > mostSeen || len(out.Images) == mostPictures {
				left++
				continue
			}
			size += len(picture)
			out.Images = append(out.Images, mcp.Image{Name: fmt.Sprintf("%s, photo %d", r.Name, i+1), Type: "image/jpeg", Data: []byte(picture)})
		}
		if len(r.Photos) == 0 {
			return nil, mcp.Refusal("There are no photos of " + r.Name + ". The person can add some on the Room page: the button with the room's name, then Add a photo of the room.")
		}
		out.Text = object{"room": r.ID, "name": r.Name, "about": r.About, "photos": len(out.Images), "couldnt_be_sent": left}
		return out, nil
	}
	return nil, mcp.Refusal("There is no such room. studio_room gives their ids.")
}

func (a asker) arrangeRoom(ctx context.Context, args struct {
	Things []object `json:"things"`
	Match  []object `json:"matches"`
	Add    object   `json:"add"`
	Room   object   `json:"room"`
	Show   string   `json:"show_room"`
	Group  object   `json:"group"`
	Area   object   `json:"area"`
	Order  []string `json:"order"`
	Remove string   `json:"remove"`
	Back   bool     `json:"back"`
}) (any, error) {
	send := object{}
	if len(args.Things) > 0 {
		things := object{}
		for _, given := range args.Things {
			id, _ := given["thing"].(string)
			if id == "" || things[id] != nil || len(given) < 2 {
				return nil, mcp.Refusal("Give each thing once, with its id from studio_room as thing, and what to change about it.")
			}
			thing := object{}
			for k, v := range given {
				if k != "thing" {
					thing[cmp.Or(map[string]string{"length": "len", "worn_by": "worn", "drawn_as": "pic", "on_the_map": "shown"}[k], k)] = v
				}
			}
			things[id] = thing
		}
		send["things"] = things
	}
	for name, v := range map[string]object{"add": args.Add, "room": args.Room, "group": args.Group, "area": args.Area} {
		if len(v) > 0 {
			send[name] = v
		}
	}
	if len(args.Match) > 0 {
		if len(args.Room) > 0 || args.Show != "" || args.Back {
			return nil, mcp.Refusal("Give matches without room, show_room or back: they are for the room shown now.")
		}
		room, err := a.matched(ctx, args.Match)
		if err != nil {
			return nil, err
		}
		send["room"] = room
	}
	if args.Show != "" {
		send["now"] = args.Show
	}
	if len(args.Order) > 0 {
		send["order"] = args.Order
	}
	if args.Remove != "" {
		send["remove"] = args.Remove
	}
	if args.Back == (len(send) > 0) {
		return nil, mcp.Refusal("Say what to change on the map, or back by itself to undo the last change to it.")
	}
	if args.Back {
		err := a.app(ctx, cameras, "POST", "/api/room/back", object{}, nil)
		return a.did("Undo the last change to the map of the room", object{"back": err == nil, "next": "studio_room shows how it is now."}, err)
	}
	var made struct {
		Made []string `json:"made"`
	}
	err := a.app(ctx, cameras, "POST", "/api/room", send, &made)
	return a.did("Change the map of the room", object{"changed": err == nil, "made": made.Made, "next": "studio_room shows how it is now. Nothing real was moved or switched."}, err)
}

func (a asker) goToArea(ctx context.Context, args struct {
	Area string `json:"area"`
}) (any, error) {
	var room struct {
		Areas []struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Scene string `json:"scene"`
		} `json:"areas"`
	}
	if err := a.app(ctx, cameras, "GET", "/api/room", nil, &room); err != nil {
		return nil, err
	}
	var id, scene string
	var names []string
	for _, x := range room.Areas {
		names = append(names, x.Name)
		if x.ID == args.Area || id == "" && strings.EqualFold(x.Name, strings.TrimSpace(args.Area)) {
			id, scene = x.ID, x.Scene
		}
	}
	if id == "" {
		return nil, mcp.Refusal("There is no such area. These are there: " + cmp.Or(strings.Join(names, ", "), "none yet; arrange_room adds one") + ".")
	}
	if scene != "" {
		var there struct {
			Scenes []struct {
				ID     string `json:"id"`
				Places object `json:"places"`
			} `json:"scenes"`
		}
		if err := a.app(ctx, cameras, "GET", "/api/scenes", nil, &there); err != nil {
			return nil, err
		}
		for _, s := range there.Scenes {
			if s.ID == scene && s.Places != nil {
				return nil, mcp.Refusal("That area has a scene that moves gimbals or sliders. If the person wants that, use go_to_scene with " + scene + ".")
			}
		}
	}
	var done object
	err := a.app(ctx, cameras, "POST", "/api/room/areas/"+url.PathEscape(id)+"/go", object{}, &done)
	delete(done, "ok")
	return a.did("Go to a place in the room", object{"went": err == nil, "what_followed": done, "next": "lights_back puts the lights back."}, err)
}

// setAir sets one blind, fan or air conditioner that the person added in Multicam.
// Multicam decides what it can do and refuses to move a blind during a recording.
func (a asker) setAir(ctx context.Context, args struct {
	Device string   `json:"device"`
	Open   *float64 `json:"open"`
	Stop   bool     `json:"stop"`
	On     *bool    `json:"on"`
	Speed  *float64 `json:"speed"`
	Mode   string   `json:"mode"`
	Temp   *float64 `json:"temp"`
}) (any, error) {
	var lights struct {
		Air []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Kind string `json:"kind"`
		} `json:"air"`
	}
	if err := a.app(ctx, cameras, "GET", "/api/lights", nil, &lights); err != nil {
		return nil, err
	}
	var id, name, kind string
	var names []string
	for _, x := range lights.Air {
		names = append(names, x.Name)
		if x.ID == args.Device || id == "" && strings.EqualFold(x.Name, strings.TrimSpace(args.Device)) {
			id, name, kind = x.ID, x.Name, x.Kind
		}
	}
	if id == "" {
		return nil, mcp.Refusal("There is no such blind, fan or air conditioner. These are there: " + cmp.Or(strings.Join(names, ", "), "none yet: find_kit looks for them in Home Assistant and add_kit adds one") + ".")
	}
	send := object{}
	if args.Stop {
		send["stop"] = true
	}
	if args.Open != nil {
		send["open"] = *args.Open
	}
	if args.On != nil {
		send["on"] = *args.On
	}
	if args.Speed != nil {
		send["speed"] = *args.Speed
	}
	if args.Mode != "" {
		send["mode"] = args.Mode
	}
	if args.Temp != nil {
		send["temp"] = *args.Temp
	}
	if len(send) == 0 || args.Stop && len(send) > 1 {
		return nil, mcp.Refusal("Say what to set: open for a blind, or stop by itself; on, speed, mode or temp for a fan or an air conditioner.")
	}
	err := a.app(ctx, cameras, "POST", "/api/air/"+url.PathEscape(id)+"/state", send, nil)
	return a.did("Set "+short(name, 60), object{"set": err == nil, "kind": kind, "next": "studio_kit shows how it is now. A blind can take a minute."}, err)
}

func (a asker) lightsBack(ctx context.Context) (any, error) {
	err := a.app(ctx, cameras, "POST", "/api/lights/back", object{}, nil)
	return a.did("Put the lights back as they were", object{"back": err == nil, "next": "studio_kit shows how they are now."}, err)
}

func (a asker) goToScene(ctx context.Context, args struct {
	Scene string `json:"scene"`
}) (any, error) {
	var there struct {
		Scenes []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Places object `json:"places"`
		} `json:"scenes"`
	}
	if err := a.app(ctx, cameras, "GET", "/api/scenes", nil, &there); err != nil {
		return nil, err
	}
	for _, s := range there.Scenes {
		if s.ID != args.Scene {
			continue
		}
		do := func(ctx context.Context) (any, error) {
			return object{"going": s.Name}, a.app(ctx, cameras, "POST", "/api/scenes/"+url.PathEscape(s.ID)+"/go", object{}, nil)
		}
		what := "go to the scene “" + short(s.Name, 60) + "”"
		if len(s.Places) > 0 {
			return a.wait("scene "+s.ID, what, kitMoves, do)
		}
		said, err := do(ctx)
		return a.did(what, said, err)
	}
	return nil, mcp.Refusal("There's no scene with that id.")
}

const kitMoves = "Gimbals or sliders will move. Check that nobody and nothing is in their way."

func (a asker) playMove(ctx context.Context, args struct {
	Move string `json:"move"`
}) (any, error) {
	var kit struct {
		Moves []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"moves"`
	}
	if err := a.app(ctx, cameras, "GET", "/api/kit", nil, &kit); err != nil {
		return nil, err
	}
	for _, m := range kit.Moves {
		if m.ID == args.Move {
			return a.wait("move "+m.ID, "play the camera move “"+short(m.Name, 60)+"”", kitMoves, func(ctx context.Context) (any, error) {
				return object{"playing": m.Name}, a.app(ctx, cameras, "POST", "/api/moves/"+url.PathEscape(m.ID)+"/play", object{}, nil)
			})
		}
	}
	return nil, mcp.Refusal("There's no move with that id.")
}

func (a asker) saveSetup(ctx context.Context, args struct {
	Name string   `json:"name"`
	As   string   `json:"as"`
	With []string `json:"with"`
}) (any, error) {
	path, send := "/api/looks", object{"name": args.Name}
	switch args.As {
	case "look":
	case "scene":
		path, send = "/api/scenes", object{"name": args.Name, "lights": true, "kit": true, "live": true}
	default:
		return nil, mcp.Refusal("Save it as a look or a scene.")
	}
	if len(args.With) > 0 {
		send["air"] = args.With
	}
	var got struct {
		ID string `json:"id"`
	}
	err := a.app(ctx, cameras, "POST", path, send, &got)
	return a.did("Save a "+args.As, object{"id": got.ID}, err)
}

func (a asker) stopMoving(ctx context.Context) (any, error) {
	err := a.app(ctx, cameras, "POST", "/api/kit/stop", object{}, nil)
	return a.did("Stop everything that moves", object{"stopped": err == nil}, err)
}

func (a asker) switchCamera(ctx context.Context, args struct {
	Camera    string `json:"camera"`
	Live      *bool  `json:"live_switching"`
	Automatic *bool  `json:"automatic"`
}) (any, error) {
	if args.Camera == "" && args.Live == nil && args.Automatic == nil {
		return nil, mcp.Refusal("Say which camera, or what to turn on or off.")
	}
	if args.Live != nil || args.Automatic != nil {
		send := object{}
		if args.Live != nil {
			send["on"] = *args.Live
		}
		if args.Automatic != nil {
			send["auto"] = *args.Automatic
		}
		if err := a.app(ctx, cameras, "POST", "/api/switcher", send, nil); err != nil || args.Camera == "" {
			return a.did("Change live switching", object{"changed": err == nil}, err)
		}
	}
	if a.inCall() { // the guest is looking at it: at once, and also if nothing was live before
		err := a.callCamera(ctx, args.Camera, nil, "assistant")
		return a.did("Choose the live camera", object{"live": args.Camera}, err)
	}
	err := a.app(ctx, cameras, "POST", "/api/switch", object{"camera_id": args.Camera, "source": "assistant"}, nil)
	return a.did("Choose the live camera", object{"live": args.Camera}, err)
}

func (a asker) setCamera(ctx context.Context, args struct {
	Camera  string `json:"camera"`
	Setting string `json:"setting"`
	Value   string `json:"value"`
}) (any, error) {
	var got struct {
		Note string `json:"note"`
	}
	err := a.app(ctx, cameras, "POST", "/api/cameras/"+url.PathEscape(args.Camera)+"/setting", object{"key": args.Setting, "value": args.Value}, &got)
	return a.did("Change a camera’s "+short(args.Setting, 40), object{"set": err == nil, "note": got.Note}, err)
}

func (a asker) markMoment(ctx context.Context) (any, error) {
	err := a.app(ctx, cameras, "POST", "/api/mark", object{"source": "assistant"}, nil)
	return a.did("Mark a moment", object{"marked": err == nil}, err)
}
