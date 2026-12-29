package premiere

import "context"

// Changing single clips. Each is checked against the timeline by the program before and after, and nothing is written over.

// Put places a stretch of something in the project, from and to in its own seconds. The picture goes on one track and the
// sound on the other, for as far as it has them. The answers are the ids of the two, empty for one it hasn't got.
func (p *Program) Put(ctx context.Context, at Place, item string, video, audio int, start, from, to float64) (picture, sound string, err error) {
	var got struct {
		Picture string `json:"videoNodeId"`
		Sound   string `json:"audioNodeId"`
	}
	err = p.ask(ctx, "overwrite_clip", at.with(map[string]any{"item_id": item, "start_seconds": start, "track_index": video, "audio_track_index": audio,
		"source_in_seconds": from, "source_out_seconds": to}), &got)
	return got.Picture, got.Sound, err
}

// Move changes when a clip begins. Unless it goes alone, what it is linked to moves as far.
func (p *Program) Move(ctx context.Context, at Place, clip string, start float64, alone bool) error {
	var got any
	return p.ask(ctx, "move_clip", at.with(map[string]any{"node_id": clip, "new_start_seconds": start, "include_linked": !alone}), &got)
}

// Begin and End make a clip shorter or longer at one side, and what is shown stays at its moment. Begin is told where in the
// source that is. Unless it goes alone, what it is linked to changes by as much.
func (p *Program) Begin(ctx context.Context, at Place, clip string, from float64, alone bool) error {
	var got any
	return p.ask(ctx, "trim_clip", at.with(map[string]any{"node_id": clip, "new_in_seconds": from, "include_linked": !alone}), &got)
}

func (p *Program) End(ctx context.Context, at Place, clip string, end float64, alone bool) error {
	var got any
	return p.ask(ctx, "set_clip_duration", at.with(map[string]any{"node_id": clip, "end_seconds": end, "include_linked": !alone}), &got)
}

// DropTrack removes a track with nothing on it. Those above it move down one.
func (p *Program) DropTrack(ctx context.Context, at Place, video bool, index int) error {
	kind := "audio"
	if video {
		kind = "video"
	}
	var got any
	return p.ask(ctx, "delete_track", at.with(map[string]any{"track_type": kind, "track_index": index}), &got)
}

// ToTrack puts a clip on another track at the same moment, with everything that was done to it. The answer is its id, which can be a new one.
func (p *Program) ToTrack(ctx context.Context, at Place, clip string, track int) (string, error) {
	var got struct {
		ID string `json:"nodeId"`
	}
	err := p.ask(ctx, "move_clip_to_track", at.with(map[string]any{"node_id": clip, "target_track_index": track}), &got)
	if got.ID == "" {
		got.ID = clip
	}
	return got.ID, err
}

// TakeOff removes a clip and leaves the gap.
func (p *Program) TakeOff(ctx context.Context, at Place, clip string, alone bool) error {
	var got any
	return p.ask(ctx, "remove_from_timeline", at.with(map[string]any{"node_id": clip, "ripple": false, "include_linked": !alone}), &got)
}

// Enable is whether a clip is seen or heard.
func (p *Program) Enable(ctx context.Context, at Place, clip string, on bool) error {
	var got any
	return p.ask(ctx, "enable_disable_clip", at.with(map[string]any{"node_id": clip, "enabled": on}), &got)
}

func (p *Program) NameTrack(ctx context.Context, at Place, video bool, index int, name string) error {
	kind := "audio"
	if video {
		kind = "video"
	}
	var got any
	return p.ask(ctx, "rename_track", at.with(map[string]any{"track_type": kind, "track_index": index, "name": name}), &got)
}

// In is what is in one of the project's folders, or at the top. A folder in a folder is written with a / between them.
func (p *Program) In(ctx context.Context, project, folder string) ([]Item, error) {
	args := map[string]any{"expected_project_path": project}
	if folder != "" {
		args["bin_path"] = folder
	}
	var got []Item
	return got, p.ask(ctx, "list_project_items", args, &got)
}
