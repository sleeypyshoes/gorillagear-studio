package premiere

import (
	"context"
	"math"
)

// Sounds and transitions. What Premiere calls them stays in here.

// Item is something in the project's own list of files and folders.
type Item struct {
	ID    string `json:"nodeId"`
	Name  string `json:"name"`
	Kind  string `json:"type"`
	Media string `json:"mediaPath"`
}

// Bin finds one of the project's top folders, and makes it if there is none. The second answer is what is in it.
func (p *Program) Bin(ctx context.Context, at Place, name string) (string, []Item, error) {
	find := func() (string, error) {
		var top []Item
		err := p.ask(ctx, "list_project_items", at.with(map[string]any{}), &top)
		for _, i := range top {
			if i.Kind == "bin" && i.Name == name && i.ID != "" {
				return i.ID, err
			}
		}
		return "", err
	}
	id, err := find()
	if err != nil {
		return "", nil, err
	}
	if id == "" {
		var got any
		if err := p.ask(ctx, "create_bin", at.with(map[string]any{"name": name}), &got); err != nil {
			return "", nil, err
		}
		if id, err = find(); err == nil && id == "" {
			err = Failed("the new folder isn't in the project")
		}
		return id, nil, err
	}
	var in []Item
	return id, in, p.ask(ctx, "list_project_items", at.with(map[string]any{"bin_path": name}), &in)
}

// Bring puts files into one of the project's folders.
func (p *Program) Bring(ctx context.Context, at Place, bin string, files []string) ([]Item, error) {
	var got struct {
		Items []Item `json:"items"`
	}
	return got.Items, p.ask(ctx, "import_media", at.with(map[string]any{"file_paths": files, "target_bin": bin}), &got)
}

// PutSound puts a piece of a sound on a sound track. What is there already is written over.
func (p *Program) PutSound(ctx context.Context, at Place, item string, track int, start, from, to float64) error {
	var got any
	// It is marked for the last piece still. The start goes back to 0 first, as it can never be after the end
	if err := p.ask(ctx, "set_item_in_out", at.with(map[string]any{"item_id": item, "in_seconds": 0, "out_seconds": to}), &got); err != nil {
		return err
	}
	if from > 0 {
		if err := p.ask(ctx, "set_item_in_out", at.with(map[string]any{"item_id": item, "in_seconds": from}), &got); err != nil {
			return err
		}
	}
	return p.ask(ctx, "overwrite_clip", at.with(map[string]any{"item_id": item, "start_seconds": start, "audio_track_index": track}), &got)
}

// Fade brings a sound clip up at its start, or down at its end. The answer is how long it takes, which Premiere may cut short.
func (p *Program) Fade(ctx context.Context, at Place, clip string, up bool, seconds float64) (float64, error) {
	edge := "end"
	if up {
		edge = "start"
	}
	var got struct {
		Long float64 `json:"actualDurationSeconds"`
	}
	return got.Long, p.ask(ctx, "add_audio_transition_to_clip", at.with(map[string]any{"node_id": clip, "position": edge, "duration_seconds": seconds}), &got)
}

// The transitions there are, in Studio's words.
const (
	Dissolve = "dissolve"
	Black    = "black"
	White    = "white"
)

var transitions = map[string]string{Dissolve: "Cross Dissolve", Black: "Dip to Black", White: "Dip to White"}

// Change puts a transition at the start or the end of a clip with a picture. The answer is how long it is.
func (p *Program) Change(ctx context.Context, at Place, clip, kind string, start bool, seconds float64) (float64, error) {
	edge := "end"
	if start {
		edge = "start"
	}
	var got struct {
		Placed []struct {
			Long float64 `json:"durationSeconds"`
		} `json:"placements"`
	}
	if err := p.ask(ctx, "add_transition_to_clip", at.with(map[string]any{"node_id": clip, "transition_name": transitions[kind], "position": edge, "duration_seconds": seconds}), &got); err != nil {
		return 0, err
	}
	long := 0.0
	for _, t := range got.Placed {
		long = math.Max(long, t.Long)
	}
	return long, nil
}
