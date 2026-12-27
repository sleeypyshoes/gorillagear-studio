package hub

import (
	"context"
	"net/url"

	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
)

// The lights, the live camera and the scenes for an AI: what Multicam's own buttons do. Moving one gimbal or slider by itself is left
// to a person beside it; stopping everything that moves is not.

func (h *Hub) kitReads() []mcp.Tool {
	return []mcp.Tool{
		{Name: "studio_kit", Title: "See the lights and scenes", Reads: true,
			Description: "The lights with how each is set, the saved looks for them, the scenes (lights, gimbals, sliders and live camera saved together), the saved camera moves, and the gimbals and sliders there are.",
			Do:          plainTool(h.toolKit)},
	}
}

func (a asker) kitTools() []mcp.Tool {
	return []mcp.Tool{
		{Name: "set_lights", Title: "Set the lights",
			Description: "Switch one light or all of them on or off, set how bright or warm one is, or use a saved look.",
			Input: object{"light": text("A light's id, from studio_kit. Leave it out for all of them, which can only be switched on or off"), "on": yesNo("true is on"),
				"brightness": number("Per cent"), "kelvin": number("Colour temperature, such as 5600. Lower is warmer"), "hue": number("0 to 360, for a coloured light"), "saturation": number("Per cent"),
				"look": text("Or a saved look's id, by itself")}, Do: withArgs(a.setLights)},
		{Name: "go_to_scene", Title: "Go to a scene", Required: []string{"scene"}, Risky: true,
			Description: "Set the studio up as a saved scene. If gimbals or sliders move in it, it waits for the person's yes, as nobody may be in their way. If a live camera would have to move, it is refused and the person chooses in Cameras.",
			Input:       object{"scene": text("The scene's id, from studio_kit")}, Do: withArgs(a.goToScene)},
		{Name: "play_move", Title: "Play a camera move", Required: []string{"move"}, Risky: true,
			Description: "Play a saved move of the gimbals and sliders, once. It moves real kit, so it waits for the person's yes.",
			Input:       object{"move": text("The move's id, from studio_kit")}, Do: withArgs(a.playMove)},
		{Name: "save_setup", Title: "Save the lights or the whole scene", Required: []string{"name", "as"},
			Description: "Save how the studio is now under a new name: a look is the lights alone; a scene is the lights, where the gimbals and sliders are, and the live camera. It never replaces one that is there.",
			Input:       object{"name": text("What to call it"), "as": pick("What to save", "look", "scene")}, Do: withArgs(a.saveSetup)},
		{Name: "stop_moving", Title: "Stop everything that moves",
			Description: "Stop every gimbal and slider at once.",
			Do:          withArgs(func(ctx context.Context, _ struct{}) (any, error) { return a.stopMoving(ctx) })},
		{Name: "switch_camera", Title: "Choose the live camera",
			Description: "Make a camera the live one, or turn live switching, or its choosing by itself, on or off.",
			Input: object{"camera": text("The camera's id, from camera_status"), "live_switching": yesNo("true switches it on"),
				"automatic": yesNo("true: Multicam chooses the camera by itself")}, Do: withArgs(a.switchCamera)},
		{Name: "set_camera", Title: "Change a camera's setting", Required: []string{"camera", "setting", "value"},
			Description: "Change one setting of a camera, such as its ISO, shutter, white balance or focus. camera_status shows the settings each has, with the choices.",
			Input:       object{"camera": text("The camera's id"), "setting": text("The setting's name, as camera_status gives it"), "value": text("One of its choices")}, Do: withArgs(a.setCamera)},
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
	return object{"lights": only(lights.Lights, "id", "name", "kind", "state", "status", "problem", "kelvin_range"),
		"looks": only(lights.Looks, "id", "name"), "scenes": list, "moves": only(kit.Moves, "id", "name", "playing", "problem"), "moving_kit": only(kit.Devices, "id", "name", "device", "status", "problem")}, nil
}

func (a asker) setLights(ctx context.Context, args struct {
	Light      string   `json:"light"`
	Look       string   `json:"look"`
	On         *bool    `json:"on"`
	Brightness *float64 `json:"brightness"`
	Kelvin     *float64 `json:"kelvin"`
	Hue        *float64 `json:"hue"`
	Saturation *float64 `json:"saturation"`
}) (any, error) {
	send := object{}
	for name, v := range map[string]*float64{"brightness": args.Brightness, "kelvin": args.Kelvin, "hue": args.Hue, "saturation": args.Saturation} {
		if v != nil {
			send[name] = *v
		}
	}
	path, what := "", "Set a light"
	switch {
	case args.Look != "":
		if args.Light != "" || args.On != nil || len(send) > 0 {
			return nil, mcp.Refusal("Use a look by itself.")
		}
		path, what = "/api/looks/"+url.PathEscape(args.Look)+"/use", "Use a look for the lights"
	case args.Light != "":
		if args.Hue != nil || args.Saturation != nil {
			send["mode"] = "colour"
		} else if args.Kelvin != nil {
			send["mode"] = "white"
		}
		if args.On != nil {
			send["on"] = *args.On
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
	Name string `json:"name"`
	As   string `json:"as"`
}) (any, error) {
	path, send := "/api/looks", object{"name": args.Name}
	switch args.As {
	case "look":
	case "scene":
		path, send = "/api/scenes", object{"name": args.Name, "lights": true, "kit": true, "live": true}
	default:
		return nil, mcp.Refusal("Save it as a look or a scene.")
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
