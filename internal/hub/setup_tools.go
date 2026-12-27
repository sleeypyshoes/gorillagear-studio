package hub

import (
	"context"
	"net/url"

	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
)

// Changing the looks and the scenes that are there. Multicam keeps what is deleted or saved over, so undo_delete brings it back.

func (a asker) setupTools() []mcp.Tool {
	which := func(what string) object { return pick(what, "look", "scene") }
	return []mcp.Tool{
		{Name: "change_setup", Title: "Change a look or a scene", Required: []string{"is", "id"},
			Description: "Rename a saved look or scene, put it with another project, or save it again as the studio is now, in one go or by themselves. It keeps its id, so whatever uses it still does. undo_delete brings back how it was before it was saved again.",
			Input: object{"is": which("What it is"), "id": text("Its id, from studio_kit"), "name": text("Its new name"), "project": text("The name of the project it is for, or \"any\" for none in particular"),
				"save_again": yesNo("true: it is how the lights, or for a scene everything it keeps, are now")}, Do: withArgs(a.changeSetup)},
		{Name: "scene_to_look", Title: "Make a look from a scene", Required: []string{"scene"},
			Description: "Save the lights of a scene as a look, without changing the lights now. The scene stays: delete_setup deletes it, if the person wants it gone.",
			Input:       object{"scene": text("The scene's id, from studio_kit"), "name": text("What to call the look. Leave it out for the scene's own name")}, Do: withArgs(a.sceneToLook)},
		{Name: "delete_setup", Title: "Delete a look or a scene", Required: []string{"is", "id"}, Risky: true,
			Description: "Delete a saved look or scene. Only when the person asks for it. A copy is kept: undo_delete brings it back.",
			Input:       object{"is": which("What it is"), "id": text("Its id, from studio_kit")}, Do: withArgs(a.deleteSetup)},
	}
}

// savedSetup is a look or a scene as Multicam has it.
type savedSetup struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Project string  `json:"project"`
	Lights  object  `json:"lights"`
	Places  object  `json:"places"`
	Live    string  `json:"live"`
	Seconds float64 `json:"seconds"`
}

// theSetup finds one, and where Multicam has it. It refuses with a Multicam that wouldn't keep a copy.
func (a asker) theSetup(ctx context.Context, is, id string) (savedSetup, string, error) {
	var there struct {
		Looks  []savedSetup `json:"looks"`
		Scenes []savedSetup `json:"scenes"`
	}
	from, path := "/api/lights", "/api/looks/"
	switch is {
	case "look":
	case "scene":
		from, path = "/api/scenes", "/api/scenes/"
	default:
		return savedSetup{}, "", mcp.Refusal("Say whether it is a look or a scene.")
	}
	if err := a.app(ctx, cameras, "GET", "/api/removed", nil, nil); err != nil {
		return savedSetup{}, "", err
	}
	if err := a.app(ctx, cameras, "GET", from, nil, &there); err != nil {
		return savedSetup{}, "", err
	}
	all := there.Looks
	if is == "scene" {
		all = there.Scenes
	}
	for _, s := range all {
		if s.ID == id {
			return s, path + url.PathEscape(id), nil
		}
	}
	return savedSetup{}, "", mcp.Refusal("There's no " + is + " with that id. studio_kit lists them.")
}

type setupUndo struct {
	Undo string `json:"undo"`
}

func (u setupUndo) in(o object) object {
	if u.Undo != "" {
		o["undo"] = "setup|" + u.Undo
	}
	return o
}

func (a asker) changeSetup(ctx context.Context, args struct {
	Is      string `json:"is"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Project string `json:"project"`
	Again   bool   `json:"save_again"`
}) (any, error) {
	if args.Name == "" && args.Project == "" && !args.Again {
		return nil, mcp.Refusal("Say what to change.")
	}
	s, path, err := a.theSetup(ctx, args.Is, args.ID)
	if err != nil {
		return nil, err
	}
	what := "Change the " + args.Is + " “" + short(s.Name, 60) + "”"
	send := object{}
	if args.Name != "" {
		send["name"], s.Name = args.Name, args.Name
	}
	if args.Project != "" {
		if args.Project == "any" {
			args.Project = ""
		}
		send["project"], s.Project = args.Project, args.Project
	}
	if len(send) > 0 {
		if err := a.app(ctx, cameras, "PATCH", path, send, nil); err != nil {
			return a.did(what, nil, err)
		}
		if args.Is == "scene" {
			a.orderChanged(nil) // a running order says its name
		}
	}
	out, undo := object{"id": s.ID, "name": s.Name, "changed": true}, setupUndo{}
	if args.Again {
		if args.Is == "look" {
			err = a.app(ctx, cameras, "PATCH", path, object{"again": true}, &undo)
		} else { // what it leaves alone, it goes on leaving alone
			err = a.app(ctx, cameras, "POST", "/api/scenes", object{"id": s.ID, "name": s.Name, "project": s.Project, "seconds": s.Seconds,
				"lights": s.Lights != nil, "kit": s.Places != nil, "live": s.Live != ""}, &undo)
		}
		if err != nil && len(send) > 0 {
			err = mcp.Refusal("Its name or project was changed, but it wasn't saved again. " + err.Error())
		}
	}
	return a.did(what, undo.in(out), err)
}

func (a asker) sceneToLook(ctx context.Context, args struct {
	Scene string `json:"scene"`
	Name  string `json:"name"`
}) (any, error) {
	s, _, err := a.theSetup(ctx, "scene", args.Scene)
	if err != nil {
		return nil, err
	}
	send := object{"scene": s.ID}
	if args.Name != "" {
		send["name"] = args.Name
	}
	var got struct {
		ID string `json:"id"`
	}
	err = a.app(ctx, cameras, "POST", "/api/looks", send, &got)
	return a.did("Make a look from the scene “"+short(s.Name, 60)+"”", object{"look": got.ID, "scene": "It is still there."}, err)
}

func (a asker) deleteSetup(ctx context.Context, args struct {
	Is string `json:"is"`
	ID string `json:"id"`
}) (any, error) {
	s, path, err := a.theSetup(ctx, args.Is, args.ID)
	if err != nil {
		return nil, err
	}
	return a.wait("delete "+args.Is+" "+s.ID, "delete the "+args.Is+" “"+short(s.Name, 60)+"”", "A copy is kept, so it can be brought back.", func(ctx context.Context) (any, error) {
		var undo setupUndo
		if err := a.app(ctx, cameras, "DELETE", path, nil, &undo); err != nil {
			return nil, err
		}
		return undo.in(object{"deleted": s.Name}), nil
	})
}

// setupBack undoes what these did.
func (a asker) setupBack(ctx context.Context, gone string) (any, error) {
	var got struct {
		Kind string `json:"kind"`
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	err := a.app(ctx, cameras, "POST", "/api/removed/"+url.PathEscape(gone)+"/restore", object{}, &got)
	return a.did("Bring back a look or a scene as it was", object{"back": got.Name, "is": got.Kind, "id": got.ID}, err)
}
