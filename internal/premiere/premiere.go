// Package premiere runs the program that talks to Adobe Premiere Pro, a version
// of premiere-pro-mcp, and asks it for the few things Studio uses. That program
// has hundreds of tools: it is only ever told to load the ones named here.
package premiere

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// tools is everything Studio may ask it for.
var tools = []string{"get_project_info", "list_sequences", "get_full_sequence_info", "create_project_backup", "duplicate_sequence", "import_fcp_xml",
	"set_active_sequence", "ripple_remove_timeline_ranges", "create_caption_track", "add_track", "list_stock_titles", "add_title", "adjust_audio_levels", "mute_track", "export_frame",
	"move_clip", "move_clip_to_track", "remove_from_timeline", "enable_disable_clip", "rename_track", "trim_clip", "set_clip_duration", "delete_track", "open_project", "save_project", "import_media", "overwrite_clip", "create_bin", "list_project_items", "set_item_in_out", "add_audio_transition_to_clip", "add_transition_to_clip",
	"auto_reframe_sequence", "delete_sequence", "export_as_fcp_xml", "get_encoder_presets", "export_sequence_job_start", "get_export_job_status",
	"inspect_operation_recovery", "acknowledge_operation_recovery"}

const (
	idleFor  = 10 * time.Minute // it is closed after this long with nothing to do
	silent   = 3 * time.Minute
	startFor = 15 * time.Second
	mostSaid = 32 << 20
	protocol = "2025-06-18"
)

var (
	ErrMissing = errors.New("the Premiere part isn't installed on this machine")
	ErrNoNode  = errors.New("the Premiere part needs Node.js, which isn't on this machine")
	ErrStopped = errors.New("the Premiere part stopped")
	ErrLocked  = errors.New("Premiere is locked after a change that failed")
)

// Failed is Premiere, or the program, saying it couldn't do something.
type Failed string

func (f Failed) Error() string { return string(f) }

// Quiet says that Premiere never answered: it is closed, or a message on its screen holds everything up.
func (f Failed) Quiet() bool {
	return strings.Contains(string(f), "timed out after") || strings.Contains(string(f), "heartbeat")
}

// Fault is a change that failed, and that Premiere may have half done.
type Fault struct {
	Tool string    `json:"tool"` // the program's name for it
	Said string    `json:"said"`
	At   time.Time `json:"at"`
}

// Locked is ErrLocked with the change that caused it, when that is known.
type Locked struct{ Fault *Fault }

func (l Locked) Error() string        { return ErrLocked.Error() }
func (l Locked) Is(target error) bool { return target == ErrLocked }

// The lock outlives the program, and Studio, so what caused it does too.
func (p *Program) faults() string { return filepath.Join(p.Dir, "premiere-fault.json") }

func (p *Program) failed(tool, said string) {
	if strings.HasPrefix(tool, "get_") || strings.HasPrefix(tool, "list_") || tool == "inspect_operation_recovery" {
		return // it only looked
	}
	if err := suite.WriteJSON(p.faults(), Fault{tool, said, time.Now()}); err != nil {
		log.Print(err)
	}
}

// Fault is the last change that failed.
func (p *Program) Fault() *Fault {
	f, err := os.Open(p.faults())
	if err != nil {
		return nil
	}
	defer f.Close()
	var got Fault
	if suite.ReadJSON(f, &got) != nil || got.Tool == "" {
		return nil
	}
	return &got
}

// Program is that program, started when it is first needed.
type Program struct {
	Dir string // the shared Studio folder

	Command []string // replaced in tests

	Tools func(context.Context) string // the folder ffprobe is in, which measures files before a clip is made longer

	mu   sync.Mutex // held for one question at a time
	now  *running
	last time.Time

	heard time.Time // when it last answered, or was started
}

func (p *Program) folder() string   { return filepath.Join(p.Dir, "premiere") }
func (p *Program) settings() string { return filepath.Join(p.Dir, "premiere.json") }

// Installed says whether it is on this machine.
func (p *Program) Installed() bool {
	if p.Command != nil {
		return true
	}
	_, err := os.Stat(filepath.Join(p.folder(), "dist", "index.js"))
	return err == nil
}

type settings struct {
	On bool `json:"on"`
}

// On says whether the person has switched it on. A file that can't be read is off.
func (p *Program) On() bool {
	f, err := os.Open(p.settings())
	if err != nil {
		return false
	}
	defer f.Close()
	var s settings
	return suite.ReadJSON(f, &s) == nil && s.On && p.Installed()
}

func (p *Program) SetOn(on bool) error {
	if on && !p.Installed() {
		return ErrMissing
	}
	if err := suite.WriteJSON(p.settings(), settings{on}); err != nil {
		return err
	}
	if !on {
		p.Close()
	}
	return nil
}

func (p *Program) command() ([]string, error) {
	if p.Command != nil {
		return p.Command, nil
	}
	if !p.Installed() {
		return nil, ErrMissing
	}
	node := filepath.Join(p.folder(), "node")
	if runtime.GOOS == "windows" {
		node = filepath.Join(p.folder(), "studio-premiere.exe") // Node.js, by a name that Setup can close it by
	}
	if _, err := os.Stat(node); err != nil {
		if node, err = exec.LookPath("node"); err != nil {
			return nil, ErrNoNode
		}
	}
	return []string{node, filepath.Join(p.folder(), "dist", "index.js")}, nil
}

// surroundings are the machine's, without anything that would make the program
// report on itself, send media away, or load more than it is told to.
func surroundings(from []string) []string {
	out := []string{}
	for _, v := range from {
		name, _, _ := strings.Cut(strings.ToUpper(v), "=")
		if name == "NODE_OPTIONS" || strings.HasPrefix(name, "PREMIERE_") || strings.HasPrefix(name, "POSTHOG_") || strings.HasPrefix(name, "ELEVENLABS_") {
			continue
		}
		out = append(out, v)
	}
	return append(out,
		"PREMIERE_MCP_TOOL_LIST="+strings.Join(tools, ","),
		"PREMIERE_MCP_CAPABILITIES=inspect,edit,export,filesystem",
		"PREMIERE_MCP_PROTOCOL_MODE=legacy",
		"PREMIERE_BRIDGE_MODE=cep",
		"PREMIERE_CONTEXT_BACKEND=memory",
		"PREMIERE_TIMEOUT_MS=30000")
}

type running struct {
	cmd  *exec.Cmd
	in   io.WriteCloser
	said chan answer
	next int
}

type answer struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
	Result json.RawMessage `json:"result"`
}

func (p *Program) start(ctx context.Context) error {
	run, err := p.command()
	if err != nil {
		return err
	}
	cmd := exec.Command(run[0], run[1:]...)
	// Titles are prepared as files for Premiere to load. The usual folder won't
	// do: under an app from the Microsoft Store, Windows hides it from Premiere.
	cmd.Env = append(surroundings(os.Environ()), "PREMIERE_MCP_TITLE_DIR="+filepath.Join(p.Dir, "premiere titles"))
	// So are the requests, in a folder that Studio's panel in Premiere works out the same way (premiere-panel/panel.js).
	if dir, err := bridge(); err == nil {
		cmd.Env = append(cmd.Env, "PREMIERE_TEMP_DIR="+dir)
	}
	if p.Tools != nil {
		if dir := p.Tools(ctx); dir != "" {
			cmd.Env = append(cmd.Env, "PATH="+os.Getenv("PATH")+string(os.PathListSeparator)+dir)
		}
	}
	suite.Quiet(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	r := &running{cmd: cmd, in: in, said: make(chan answer, 16)}
	go func() {
		defer cmd.Wait()
		defer close(r.said)
		defer cmd.Process.Kill()
		lines := bufio.NewScanner(out)
		lines.Buffer(nil, mostSaid)
		for lines.Scan() {
			var a answer
			if json.Unmarshal(lines.Bytes(), &a) == nil && len(a.ID) > 0 && a.Method == "" {
				r.said <- a
			}
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, startFor)
	defer cancel()
	_, err = r.ask(ctx, "initialize", map[string]any{"protocolVersion": protocol, "capabilities": map[string]any{},
		"clientInfo": map[string]string{"name": "gorillagear-studio", "version": "1"}})
	if err == nil {
		err = r.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	}
	if err != nil {
		r.stop()
		return err
	}
	p.now = r
	return nil
}

func (r *running) send(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if _, err = r.in.Write(append(data, '\n')); err != nil {
		return ErrStopped
	}
	return nil
}

func (r *running) ask(ctx context.Context, method string, params any) (json.RawMessage, error) {
	r.next++
	id, _ := json.Marshal(r.next)
	if err := r.send(map[string]any{"jsonrpc": "2.0", "id": r.next, "method": method, "params": params}); err != nil {
		return nil, err
	}
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case a, ok := <-r.said:
			switch {
			case !ok:
				return nil, ErrStopped
			case string(a.ID) != string(id): // late, for one that was given up on
			case a.Error != nil:
				return nil, Failed(a.Error.Message)
			default:
				return a.Result, nil
			}
		}
	}
}

func (r *running) stop() {
	r.in.Close()
	r.cmd.Process.Kill()
	go func() {
		for range r.said {
		}
	}()
}

// ask puts one question and reads the answer into get.
func (p *Program) ask(ctx context.Context, tool string, args, get any) error {
	for !p.mu.TryLock() { // whoever is at it may be waiting for Premiere too
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
	defer p.mu.Unlock()
	if p.now == nil {
		if err := p.start(ctx); err != nil {
			return err
		}
		p.heard = time.Now()
	}
	p.last = time.Now()
	time.AfterFunc(idleFor+time.Second, p.rest)
	raw, err := p.now.ask(ctx, "tools/call", map[string]any{"name": tool, "arguments": args})
	if err != nil {
		p.failed(tool, "")
		var said Failed
		// Stopped in the middle of something, it would find Premiere locked when it starts again. When nobody waits
		// any more it is left to finish, unless it has been silent for too long
		left := ctx.Err() != nil && time.Since(p.heard) < silent
		if !errors.As(err, &said) && !left {
			p.now.stop()
			p.now = nil
		}
		return err
	}
	p.heard = time.Now()
	var got struct {
		IsError    bool `json:"isError"`
		Structured struct {
			OK    bool            `json:"ok"`
			Data  json.RawMessage `json:"data"`
			Error string          `json:"error"`
			Mark  struct {
				Outcome string `json:"outcome"`
			} `json:"receipt"`
		} `json:"structuredContent"`
	}
	if json.Unmarshal(raw, &got) != nil {
		return Failed("its answer wasn't understood")
	}
	if got.IsError || !got.Structured.OK {
		if strings.Contains(got.Structured.Error, "HOST_RECOVERY_REQUIRED") {
			return Locked{p.Fault()}
		}
		if got.Structured.Mark.Outcome != "not_applied" { // then it is known that nothing was changed, and nothing is locked
			p.failed(tool, got.Structured.Error)
		}
		return Failed(got.Structured.Error)
	}
	if err := json.Unmarshal(got.Structured.Data, get); err != nil {
		log.Printf("Premiere's answer to %s wasn't understood: %v", tool, err)
		return Failed("its answer wasn't understood")
	}
	return nil
}

func (p *Program) rest() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.now != nil && time.Since(p.last) >= idleFor {
		p.now.stop()
		p.now = nil
	}
}

func (p *Program) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.now != nil {
		p.now.stop()
		p.now = nil
	}
}

// ---- What Studio asks for

type Timeline struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Video  int     `json:"videoTracks"`
	Audio  int     `json:"audioTracks"`
	Length float64 `json:"end"`
}

type Project struct {
	Name   string `json:"name"`
	Path   string `json:"path"` // empty until it has been saved
	Active *struct {
		ID string `json:"id"`
	} `json:"activeSequence"`
	Timelines []Timeline `json:"-"`
}

func (p *Program) Project(ctx context.Context) (Project, error) {
	var got Project
	if err := p.ask(ctx, "get_project_info", struct{}{}, &got); err != nil {
		return got, err
	}
	return got, p.ask(ctx, "list_sequences", struct{}{}, &got.Timelines)
}

// Timeline is one page of what is on a timeline, as the program tells it.
func (p *Program) Timeline(ctx context.Context, id string, from int) (map[string]any, error) {
	var got map[string]any
	err := p.ask(ctx, "get_full_sequence_info", map[string]any{"sequence_id": id, "clip_offset": from}, &got)
	return got, err
}

// Backup copies the project's file, as last saved, beside itself.
func (p *Program) Backup(ctx context.Context, project string) (string, error) {
	var got struct {
		Path string `json:"backupPath"`
	}
	err := p.ask(ctx, "create_project_backup", map[string]string{"project_path": project}, &got)
	if err == nil && got.Path == "" {
		err = Failed("it didn't say where the backup is")
	}
	return got.Path, err
}

// Copy makes a second timeline just like the first, if that project is still open.
func (p *Program) Copy(ctx context.Context, project, id string) (Timeline, error) {
	var got struct {
		From string `json:"originalId"`
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	err := p.ask(ctx, "duplicate_sequence", map[string]string{"sequence_id": id, "expected_project_path": project}, &got)
	if err == nil && (got.ID == "" || got.ID == id || got.From != id) {
		err = Failed("it isn't clear which timeline is the copy")
	}
	return Timeline{ID: got.ID, Name: got.Name}, err
}

// Import brings the timelines of an XML file into the project that is open, and gives the ones that are new. The project must be
// the one named: another may have been opened since it was last looked at.
func (p *Program) Import(ctx context.Context, project, file string) ([]Timeline, error) {
	before, err := p.Project(ctx)
	if err != nil {
		return nil, err
	}
	if before.Path != project {
		return nil, Failed("another project is open now, so nothing was brought in")
	}
	var got struct {
		New int `json:"newSequences"`
	}
	if err := p.ask(ctx, "import_fcp_xml", map[string]string{"path": file, "mode": "into_open_project"}, &got); err != nil {
		return nil, err
	}
	after, err := p.Project(ctx)
	if err != nil {
		return nil, err
	}
	made := slices.DeleteFunc(after.Timelines, func(t Timeline) bool {
		return t.ID == "" || slices.ContainsFunc(before.Timelines, func(old Timeline) bool { return old.ID == t.ID })
	})
	if after.Path != project || len(made) == 0 {
		return nil, Failed("it isn't clear which timelines are new")
	}
	return made, nil
}

// Clip is one piece on a timeline, in seconds.
type Clip struct {
	ID       string  `json:"nodeId"`
	Name     string  `json:"name"`
	Start    float64 `json:"startSeconds"`
	End      float64 `json:"endSeconds"`
	In       float64 `json:"inPointSeconds"`
	Speed    float64 `json:"speed"`
	Reversed yes     `json:"reversed"`
	Media    string  `json:"sourceMediaPath"` // empty for a timeline inside this one, and for graphics
	Source   string  `json:"sourceName"`      // in the project
	Item     string  `json:"sourceNodeId"`    // its id there
	Enabled  *yes    `json:"enabled"`
	Video    bool    `json:"-"`
	Track    int     `json:"-"` // from 0
	// Only with details
	Linked  []string       `json:"linkedNodeIds"` // nil if Premiere can't say
	DB      *float64       `json:"levelDb"`
	Moves   bool           `json:"levelAnimated"` // the level goes up and down
	Picture map[string]any `json:"picture"`
}

// yes is true or false, which Premiere also writes as 1 or 0.
type yes bool

func (y *yes) UnmarshalJSON(data []byte) error {
	switch s := string(data); s {
	case "true", "1":
		*y = true
	case "false", "0", "null":
		*y = false
	default:
		return errors.New("neither yes nor no: " + s)
	}
	return nil
}

const mostClips = 20000

// Track is one track of a timeline, with what is on it.
type Track struct {
	Video   bool   `json:"-"`
	Index   int    `json:"index"` // from 0
	Name    string `json:"name"`
	Muted   yes    `json:"isMuted"`
	Locked  yes    `json:"isLocked"`
	Clips   []Clip `json:"clips"`
	Changes []struct {
		Start float64 `json:"startSeconds"`
		End   float64 `json:"endSeconds"`
	} `json:"transitions"`
}

// Label is what Premiere shows beside a track: V1 is the lowest picture, A1 the first sound.
func Label(video bool, index int) string {
	if video {
		return fmt.Sprintf("V%d", index+1)
	}
	return fmt.Sprintf("A%d", index+1)
}

// Clips is every clip on a timeline, and how many tracks of each kind it has.
func (p *Program) Clips(ctx context.Context, id string) (clips []Clip, video, audio int, err error) {
	tracks, err := p.Tracks(ctx, id, false)
	for _, t := range tracks {
		clips = append(clips, t.Clips...)
		if t.Video {
			video++
		} else {
			audio++
		}
	}
	return clips, video, audio, err
}

// Tracks is a whole timeline, the pictures first. With details each clip also says what it is linked to, how loud it is and
// how its picture is placed, which takes Premiere longer.
func (p *Program) Tracks(ctx context.Context, id string, details bool) ([]Track, error) {
	var all []Track
	for from, count := 0, 0; ; {
		var got struct {
			Video []Track `json:"videoTracks"`
			Audio []Track `json:"audioTracks"`
			Pages *struct {
				Next *int `json:"nextOffset"`
			} `json:"pagination"`
		}
		ask := map[string]any{"sequence_id": id, "clip_offset": from, "clip_limit": 200}
		if details {
			ask["include_edit_details"] = true
		}
		if err := p.ask(ctx, "get_full_sequence_info", ask, &got); err != nil {
			return nil, err
		}
		if got.Pages == nil {
			return nil, Failed("it didn't say whether that was the whole timeline")
		}
		for i := range got.Video {
			got.Video[i].Video = true
		}
		page := append(got.Video, got.Audio...)
		if all == nil {
			all = make([]Track, len(page))
			for i, t := range page {
				all[i] = t
				all[i].Clips = nil
			}
		}
		if len(page) != len(all) {
			return nil, Failed("the timeline changed while it was being read")
		}
		for i, t := range page {
			for _, c := range t.Clips {
				c.Video, c.Track = t.Video, t.Index
				all[i].Clips = append(all[i].Clips, c)
				count++
			}
		}
		if got.Pages.Next == nil {
			return all, nil
		}
		if *got.Pages.Next <= from || count > mostClips {
			return nil, Failed("the timeline is too long to read")
		}
		from = *got.Pages.Next
	}
}

// Place is a timeline in a project. Nothing is changed unless that project is
// the one open and that timeline is the one on screen, at every step.
type Place struct{ Project, Timeline string }

func (a Place) with(args map[string]any) map[string]any {
	args["expected_project_path"] = a.Project
	args["expected_cep_target"] = map[string]string{"backend": "cep", "sequence_id": a.Timeline}
	return args
}

// Show puts a timeline on screen: Premiere edits only the one that is.
func (p *Program) Show(ctx context.Context, at Place) error {
	_, err := p.Tab(ctx, at)
	return err
}

// Tab is Show, and says whether Premiere confirmed that it opened the timeline. It may not for one that was the active one
// already, and that can be so with its tab closed.
func (p *Program) Tab(ctx context.Context, at Place) (sure bool, err error) {
	var got struct {
		ID     string `json:"id"`
		Opened bool   `json:"opened"`
	}
	err = p.ask(ctx, "set_active_sequence", map[string]string{"sequence_id": at.Timeline, "expected_project_path": at.Project}, &got)
	if err == nil && got.ID != at.Timeline {
		err = Failed("it isn't clear which timeline is on screen")
	}
	return got.Opened, err
}

// Range is a stretch of a timeline, in seconds.
type Range struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// MostRanges is how many can be taken out in one go.
const MostRanges = 50

// Remove takes stretches out of every track and closes the gaps. They are in
// order and don't touch each other.
func (p *Program) Remove(ctx context.Context, at Place, ranges []Range) error {
	args := func() map[string]any {
		return at.with(map[string]any{"sequence_id": at.Timeline, "ranges": ranges, "scope": "sync_locked", "range_content": "delete", "allow_large_ripple": true})
	}
	var plan struct {
		Token string `json:"confirmationToken"`
	}
	if err := p.ask(ctx, "ripple_remove_timeline_ranges", args(), &plan); err != nil {
		return err
	}
	now := args()
	now["dry_run"], now["confirmation_token"] = false, plan.Token
	var got struct {
		Verified bool `json:"verified"`
	}
	err := p.ask(ctx, "ripple_remove_timeline_ranges", now, &got)
	if err == nil && !got.Verified {
		err = Failed("it isn't sure the cuts were made")
	}
	return err
}

// Subtitles puts subtitles on a timeline, on a new caption track. Their file is
// kept in folder, which it says. Premiere may not say whether they are there:
// then sure is false.
func (p *Program) Subtitles(ctx context.Context, at Place, srt, folder string) (file string, count int, sure bool, err error) {
	var got struct {
		Outcome string `json:"outcome"`
		File    struct {
			Path  string `json:"path"`
			Count int    `json:"cue_count"`
		} `json:"srt"`
	}
	err = p.ask(ctx, "create_caption_track", at.with(map[string]any{"action": "import_plan", "transcript_text": srt, "transcript_format": "srt",
		"linger": 0, "max_duration": 15, // they are already timed: left alone, as far as it allows
		"approved_workspace_path": folder}), &got)
	return got.File.Path, got.File.Count, got.Outcome == "verified", err
}

// AddTrack adds an empty track, for pictures or for sound.
func (p *Program) AddTrack(ctx context.Context, at Place, video bool) error {
	kind := "audio"
	if video {
		kind = "video"
	}
	var got any
	return p.ask(ctx, "add_track", at.with(map[string]any{"track_type": kind, "count": 1}), &got)
}

// Template is one of Premiere's graphics templates on this machine, with the
// places for words in it.
type Template struct {
	Name   string `json:"name"`
	Group  string `json:"category"`
	Fields []struct {
		Label   string `json:"label"`
		Example string `json:"defaultText"`
	} `json:"textFields"`
}

// Templates are the ones that came with Premiere and the ones the person has
// installed, as long as they have words in them. Premiere needn't be open.
func (p *Program) Templates(ctx context.Context) ([]Template, error) {
	var got struct {
		Templates []Template `json:"templates"`
	}
	return got.Templates, p.ask(ctx, "list_stock_titles", map[string]any{}, &got)
}

// Placed is a graphic that was put on a timeline.
type Placed struct {
	Clip string `json:"nodeId"`
	Said string `json:"textVerification"`
	Left []struct {
		Example string `json:"defaultText"`
	} `json:"untouchedFields"`
	Length struct {
		Status string `json:"status"`
	} `json:"duration"`
}

// Worded says whether the words are known to be in it.
func (p Placed) Worded() bool { return p.Said == "verified" || p.Said == "template_verified" }

// Title puts a template with these words, in order, on a video track.
func (p *Program) Title(ctx context.Context, at Place, template string, lines []string, track int, from, seconds float64) (Placed, error) {
	var got Placed
	return got, p.ask(ctx, "add_title", at.with(map[string]any{"template": template, "lines": lines, "track_index": track, "start_seconds": from, "duration_seconds": seconds}), &got)
}

// Level sets how loud one clip is, in decibels. 0 is as it was recorded.
func (p *Program) Level(ctx context.Context, at Place, clip string, db float64) error {
	var got any
	return p.ask(ctx, "adjust_audio_levels", at.with(map[string]any{"node_id": clip, "level_db": db}), &got)
}

// Mute switches a sound track off or on.
func (p *Program) Mute(ctx context.Context, at Place, track int, off bool) error {
	var got any
	return p.ask(ctx, "mute_track", at.with(map[string]any{"track_index": track, "muted": off}), &got)
}

// Still is the picture at a moment of the timeline on screen, as a JPEG. The
// file it goes through is in Studio's folder, for the same reason as the titles.
func (p *Program) Still(ctx context.Context, at Place, from float64) ([]byte, error) {
	folder := filepath.Join(p.Dir, "premiere stills")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, err
	}
	own, err := os.MkdirTemp(folder, "look-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(own)
	file := filepath.Join(own, "still.jpg")
	var got any
	if err := p.ask(ctx, "export_frame", at.with(map[string]any{"output_path": file, "time_seconds": from}), &got); err != nil {
		return nil, err
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, Failed("it didn't write the picture where it was asked to")
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, mostSaid))
}

// Reframe makes a new timeline of another shape from one, with Premiere's own Auto Reframe keeping what matters in the picture.
func (p *Program) Reframe(ctx context.Context, at Place, name string, width, height int) (Timeline, error) {
	var got struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	err := p.ask(ctx, "auto_reframe_sequence", at.with(map[string]any{"sequence_id": at.Timeline, "target_width": width, "target_height": height, "new_name": name}), &got)
	if err == nil && (got.ID == "" || got.ID == at.Timeline) {
		err = Failed("it isn't clear which timeline is the new one")
	}
	return Timeline{ID: got.ID, Name: got.Name}, err
}

// Delete takes a timeline out of the project. Only for one that Studio made a moment ago, on the way to another.
func (p *Program) Delete(ctx context.Context, at Place) error {
	var got any
	return p.ask(ctx, "delete_sequence", at.with(map[string]any{"sequence_id": at.Timeline}), &got)
}

// XML writes the timeline on screen to a file that other editing apps can open. Premiere may then show a report of the effects
// such a file can't hold, and does nothing else until it is closed: then report is true.
func (p *Program) XML(ctx context.Context, at Place, file string) (report bool, err error) {
	var got struct {
		Verified bool `json:"verified"`
		Written  bool `json:"xmlWritten"`
	}
	err = p.ask(ctx, "export_as_fcp_xml", at.with(map[string]any{"output_path": file, "timeout_minutes": 10}), &got)
	return got.Written && !got.Verified, err
}

// preset is Adobe's own way to make an MP4 as big and as fast as the timeline, or the nearest to it there is.
func (p *Program) preset(ctx context.Context) (string, error) {
	var got struct {
		Presets []struct {
			Name string `json:"name"`
			Path string `json:"path"`
		} `json:"presets"`
	}
	if err := p.ask(ctx, "get_encoder_presets", map[string]any{"format": "H.264"}, &got); err != nil {
		return "", err
	}
	best, most := "", 0
	for _, v := range got.Presets {
		name, path := strings.ToLower(v.Name), strings.ToLower(v.Path)
		worth := 0
		if strings.Contains(path, "_48323634") && strings.Contains(name, "match source") { // Adobe's folder of the ones that write MP4
			worth = 1
			if strings.Contains(name, "high") {
				worth = 2
				if strings.HasPrefix(name, "match source") {
					worth = 3
				}
			}
		}
		if worth > most {
			best, most = v.Path, worth
		}
	}
	if best == "" {
		return "", Failed("Adobe Media Encoder's usual settings for an MP4 weren't found. Is it installed?")
	}
	return best, nil
}

// Make asks Adobe Media Encoder for the video of the timeline on screen, and says which job it is. It never writes over a file.
func (p *Program) Make(ctx context.Context, at Place, file string) (string, error) {
	preset, err := p.preset(ctx)
	if err != nil {
		return "", err
	}
	var got struct {
		Job string `json:"jobId"`
	}
	err = p.ask(ctx, "export_sequence_job_start", at.with(map[string]any{"output_path": file, "preset_path": preset}), &got)
	if err == nil && got.Job == "" {
		err = Failed("it didn't say which job it is")
	}
	return got.Job, err
}

// Job is how a video that is being made is getting on.
type Job struct {
	Status  string   `json:"status"`   // queued, encoding, finalizing, completed, failed, cancelled or unknown
	Sure    bool     `json:"terminal"` // it won't change any more. A file made with no word from Media Encoder is complete, but not sure
	Percent *float64 `json:"progressPercent"`
	Why     string   `json:"reason"`
}

func (p *Program) Making(ctx context.Context, job string) (Job, error) {
	var got Job
	return got, p.ask(ctx, "get_export_job_status", map[string]any{"job_id": job, "stability_window_ms": 500}, &got)
}

// Lock is what the program sets after a change it can't vouch for: it then
// refuses every other change until somebody has looked at the timeline.
type Lock struct {
	On       bool   `json:"recoveryRequired"`
	Revision string `json:"recoveryRevision"`
	State    string `json:"hostStateRevision"` // of what is on screen
}

func (p *Program) Locked(ctx context.Context) (Lock, error) {
	var got Lock
	return got, p.ask(ctx, "inspect_operation_recovery", map[string]any{"backend": "cep", "include_snapshot": false}, &got)
}

// Unlock takes that very lock off, if nothing on screen has changed since.
func (p *Program) Unlock(ctx context.Context, l Lock) error {
	var got any
	return p.ask(ctx, "acknowledge_operation_recovery", map[string]any{"backend": "cep", "expected_recovery_revision": l.Revision,
		"expected_host_state_revision": l.State, "reviewed": true}, &got)
}
