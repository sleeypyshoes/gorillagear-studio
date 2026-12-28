package hub

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/edits"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
)

// What an AI has for the Editor page. The premiere_ tools note on it what they
// do by themselves. These are for the rest: which step it is on, the words of
// each video, and edits made through another app's own connector. An AI can
// write a post, and never approve one.

const (
	shortWide = 1080
	shortHigh = 1920
	mostShort = 180.0 // seconds: YouTube's limit for a Short
)

func (h *Hub) editorTools(who connect.AI) []mcp.Tool {
	a := asker{h, who}
	list := []mcp.Tool{{Name: "editor_status", Title: "See the Editor page", Reads: true,
		Description: "The edit on Studio's Editor page: its app, its steps, whether the person has taken over, and each video that comes out of it, with its timeline, its words and whether the person has approved them. Read this when you begin on an edit or come back to one.",
		Do:          plainTool(h.editorStatus)}}
	if !who.Does() {
		return list
	}
	list = append(list,
		mcp.Tool{Name: "editor_start", Title: "Start an edit on the page", Required: []string{"project", "app"},
			Description: "Put a project on Studio's Editor page, so the person can follow the edit there. An edit in Premiere through the premiere_ tools gets there by itself.",
			Input:       object{"project": text("The Studio project's id, from list_projects"), "app": pick("Where it is edited", edits.Premiere, edits.Resolve, edits.FinalCut)},
			Do:          withArgs(a.editorStart)},
		mcp.Tool{Name: "editor_progress", Title: "Say how the edit is going",
			Description: "Tell the person's Editor page where you are. Call it when you begin a step and when you end one, and with ready once everything they asked for is done, which is when they watch it. The premiere_ tools note what they do by themselves. If you edit through another app's connector, give each thing you did as did.",
			Input: object{"step": pick("Which step", edits.Steps...), "state": pick("now when you begin it, done when it ends", edits.Now, edits.Done),
				"note": text("A few plain words under the step, such as: 24:10 became 8:42"), "did": text("One thing you have just done, in plain words, for the list of what's been done"),
				"ready": object{"type": "boolean", "description": "true once the whole edit is ready to be watched"}},
			Do: withArgs(a.editorProgress)},
		mcp.Tool{Name: "editor_add_video", Title: "Add a video to the page", Required: []string{"kind", "name"},
			Description: "Put a video on the list on the Editor page: the long one, or a short. Only for one made without premiere_copy_timeline, premiere_open_edit or premiere_short, which do it themselves.",
			Input:       object{"kind": pick("The long video, or a short", edits.Long, edits.Short), "name": text("What to call it"), "seconds": seconds("How long it is")},
			Do:          withArgs(a.editorAdd)},
		mcp.Tool{Name: "editor_change_video", Title: "Rename or take off a video", Required: []string{"video", "do"},
			Description: "Change the list on the Editor page: rename a video, make another with the same words, take one off, or put one back that was taken off. Timelines and files stay as they are. A video that is a timeline in Premiere has its name from there.",
			Input:       object{"video": text("The video's id, from editor_status"), "do": pick("What to do", "rename", "duplicate", "take_off", "put_back"), "name": text("With rename: its new name")},
			Do:          withArgs(a.editorChange)},
		mcp.Tool{Name: "editor_post", Title: "Write a video's post", Required: []string{"video", "title", "description", "hashtags"},
			Description: "Write the words a video goes out with. Do it once the video is as it will be, from what is really said in it (premiere_words), and claim nothing that isn't. The person reads it on the Editor page, changes what they like and approves it there: only they can, so never say that it is approved or posted. Nothing is uploaded.",
			Input: object{"video": text("The video's id, from editor_status"), "title": text("Up to 100 letters"), "description": text("For the long video, a paragraph or two. For a short, a sentence"),
				"hashtags": text("A few, with spaces between them, such as: #cycling #bikereview"),
				"places":   object{"type": "array", "items": object{"type": "string", "enum": edits.Places}, "description": "Where it is meant for. The long one is wide, so leave TikTok and Instagram out. As it was if left out"},
				"replace":  object{"type": "boolean", "description": "true only when the person asked you to change words they wrote themself"}},
			Do: withArgs(a.editorPost)})
	return list
}

// premiereVideos are the tools for what comes out of an edit in Premiere.
func (a asker) premiereVideos() []mcp.Tool {
	piece := object{"type": "object", "additionalProperties": false, "required": []string{"start", "end"},
		"properties": object{"start": seconds("Where it begins"), "end": seconds("Where it ends")}}
	return []mcp.Tool{
		{Name: "premiere_short", Title: "Make a short", Required: []string{"timeline", "name", "length", "pieces"},
			Description: "Make a tall video for YouTube Shorts, TikTok and Instagram out of your own copy of a timeline. It becomes a timeline of its own, 1080 by 1920, with Premiere keeping what matters in the picture. Your copy isn't changed. Choose a part that makes sense by itself and begins with something worth stopping for, up to three minutes and best under one. Graphics and subtitles come along from the copy, so make shorts before you add wide ones, or look at each with premiere_look and tell the person what is cut off. Then the short is yours to edit like any copy. It takes a minute or more.",
			Input: object{"timeline": text(ownCopy), "name": text("What to call it, in a few words the person will know it by"), "length": seconds("How long the timeline was when you read it, from premiere_project"),
				"pieces": object{"type": "array", "minItems": 1, "maxItems": mostPieces, "items": piece, "description": "What to keep, in seconds on the timeline. They follow each other in the order they have there"}},
			Do: withArgs(a.premiereShort)},
		{Name: "premiere_xml", Title: "Save a timeline as XML", Required: []string{"video"},
			Description: "Save one of the videos on the Editor page as an XML file, which other editing apps can open. It goes in the project's Finished folder.",
			Input:       object{"video": text("The video's id, from editor_status")},
			Do:          withArgs(a.premiereXML)},
	}
}

func editorRefusal(err error) error {
	var p edits.Problem
	if errors.As(err, &p) {
		return mcp.Refusal(string(p))
	}
	return err
}

func (h *Hub) editorStatus(ctx context.Context) (any, error) {
	e, ok := h.edits.Now()
	if !ok {
		return object{"edit": nil, "next": "No edit is on the Editor page. It gets there when the person starts one, when you use premiere_open_edit or premiere_copy_timeline, or with editor_start."}, nil
	}
	steps := object{}
	for _, k := range edits.Steps {
		s := e.Steps[k]
		state := s.State
		if state == "" {
			state = "not begun"
		}
		steps[k] = state
	}
	videos := []object{}
	for _, v := range e.Videos {
		out := object{"video": v.ID, "kind": v.Kind, "name": v.Name, "seconds": round(v.Seconds), "title": v.Post.Title, "description": v.Post.Words, "hashtags": v.Post.Tags, "places": v.Post.Places,
			"approved": v.Approved != 0, "written_by_the_person": v.Hand}
		if v.Timeline != "" {
			out["timeline"] = v.Timeline
		}
		if v.Stale {
			out["read_it_again"] = "The person may have changed it. Read it with premiere_timeline before you change anything."
		}
		if v.Gone {
			out["gone"] = "Its timeline isn't in the project any more."
		}
		if v.State != "" {
			out["file"] = v.State
		}
		videos = append(videos, out)
	}
	out := object{"name": e.Name, "app": e.App, "steps": steps, "ready": e.Ready, "videos": videos}
	if e.Project != "" {
		out["project"] = e.Project
	}
	if e.File != "" {
		out["premiere_project"] = e.File
	}
	if e.Helper == "" {
		out["note"] = "The person chose to do this one by themself. Only help with what they ask for."
	}
	if e.Paused {
		out["taken_over"] = tookOver
	}
	return out, nil
}

const tookOver = "The edit has been taken over by hand, so nothing can be changed until Carry on is pressed on the Editor page in Studio. Looking still works. Say so, and wait."

func (a asker) editorStart(ctx context.Context, args struct {
	Project string `json:"project"`
	App     string `json:"app"`
}) (any, error) {
	p, err := a.shownProject(a.studioID(ctx, args.Project))
	if err != nil {
		return nil, editorRefusal(err)
	}
	e, err := a.edits.Start(edits.Edit{Name: p.Name, Project: p.ID, App: args.App, Helper: a.who.ID, Named: a.who.Name})
	if err != nil {
		return nil, editorRefusal(err)
	}
	return object{"edit": e.Name, "next": "It is on the Editor page. Use editor_progress as you go."}, nil
}

// onPage changes the edit on the page.
func (a asker) onPage(do func(*edits.Edit) error) error {
	e, ok := a.edits.Now()
	if !ok {
		return mcp.Refusal("No edit is on the Editor page. Start one with editor_start.")
	}
	return editorRefusal(a.edits.Change(e.ID, do))
}

func (a asker) editorProgress(ctx context.Context, args struct {
	Step  string `json:"step"`
	State string `json:"state"`
	Note  string `json:"note"`
	Did   string `json:"did"`
	Ready bool   `json:"ready"`
}) (any, error) {
	if args.Step == "" && args.Did == "" && !args.Ready {
		return nil, mcp.Refusal("Say which step, or what you did, or that it's ready.")
	}
	now := time.Now()
	paused, id := false, ""
	err := a.onPage(func(e *edits.Edit) error {
		id = e.ID
		if args.Step != "" {
			state := args.State
			if state == "" {
				state = edits.Now
			}
			if err := e.Work(args.Step, state, args.Note, now); err != nil {
				return err
			}
		}
		if args.Did != "" {
			e.Did(a.who.Name, short(args.Did, 200), now)
		}
		if args.Ready {
			e.Finish()
		}
		e.Last, paused = now.UnixMilli(), e.Paused
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := object{"noted": true}
	if paused {
		out["taken_over"] = tookOver
	}
	if args.Ready {
		go a.longPicture(id)
		out["next"] = "Tell the person that it's ready to watch, and where: the Editor page in Studio. If a video there has no words yet, write them with editor_post."
	}
	return out, nil
}

func (a asker) editorAdd(ctx context.Context, args struct {
	Kind    string  `json:"kind"`
	Name    string  `json:"name"`
	Seconds float64 `json:"seconds"`
}) (any, error) {
	id := ""
	err := a.onPage(func(e *edits.Edit) error {
		v, err := e.Add(args.Kind, short(args.Name, 80), "", args.Seconds)
		if err == nil {
			id = v.ID
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return object{"video": id, "next": "Write its words with editor_post."}, nil
}

func (a asker) editorChange(_ context.Context, args struct {
	Video string `json:"video"`
	Do    string `json:"do"`
	Name  string `json:"name"`
}) (any, error) {
	out := object{"video": args.Video, "changed": true}
	err := a.onPage(func(e *edits.Edit) error {
		switch args.Do {
		case "rename":
			return e.Rename(args.Video, args.Name)
		case "duplicate":
			n, err := e.Another(args.Video)
			if err == nil {
				out["video"] = n.ID
			}
			return err
		case "take_off":
			return e.Drop(args.Video)
		case "put_back":
			return e.Back(args.Video, "")
		}
		return edits.Problem("Say what to do with it.")
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (a asker) editorPost(ctx context.Context, args struct {
	Video    string   `json:"video"`
	Title    string   `json:"title"`
	Words    string   `json:"description"`
	Hashtags string   `json:"hashtags"`
	Places   []string `json:"places"`
	Replace  bool     `json:"replace"`
}) (any, error) {
	name := ""
	err := a.onPage(func(e *edits.Edit) error {
		v := e.Video(args.Video)
		if v == nil {
			return mcp.Refusal("There's no video with that id. They are in editor_status.")
		}
		p := edits.Post{Title: args.Title, Words: args.Words, Tags: args.Hashtags, Places: args.Places}
		if args.Places == nil {
			p.Places = v.Post.Places
		}
		if err := v.Write(p, a.who.Name, args.Replace); err != nil {
			if v.Hand && !args.Replace {
				return mcp.Refusal(err.Error() + " Leave it, or ask them, and pass replace if they say yes.")
			}
			return err
		}
		name = v.Name
		e.Last = time.Now().UnixMilli()
		e.Did(a.who.Name, "Wrote the post for “"+v.Name+"”", time.Now())
		return nil
	})
	if err != nil {
		return nil, err
	}
	return object{"video": args.Video, "name": name, "approved": false, "next": "The person reads and approves it on the Editor page in Studio, under Posts."}, nil
}

// ---- What the premiere_ tools leave on the page

// worked notes something that was done in a project of Premiere's. An edit that isn't on the page yet is put there.
type worked struct {
	project  string // Premiere's file
	studio   string // Studio's project, when that is known
	timeline string
	step     string
	note     string // under the step
	what     string
	changed  bool // the timeline is not what it was
}

func (a asker) worked(w worked, more func(*edits.Edit) error) {
	e, ok := a.edits.In(w.project)
	now, open := a.edits.Now()
	switch {
	case w.studio != "" && (!ok || e.Project != w.studio):
		n := edits.Edit{Project: w.studio, App: edits.Premiere, File: w.project, Helper: a.who.ID, Named: a.who.Name}
		if p, err := a.shownProject(w.studio); err == nil {
			n.Name = p.Name
		}
		e, ok = a.begin(n)
	case ok:
	case open && now.App == edits.Premiere && now.File == "": // it was started before the project was opened
		e, ok = now, true
	default:
		e, ok = a.begin(edits.Edit{Name: strings.TrimSuffix(filepath.Base(strings.ReplaceAll(w.project, `\`, "/")), ".prproj"), App: edits.Premiere, File: w.project, Helper: a.who.ID, Named: a.who.Name})
	}
	if !ok {
		return
	}
	at := time.Now()
	a.edits.Change(e.ID, func(e *edits.Edit) error {
		e.File = w.project
		if e.Helper == a.who.ID || e.Helper == "" && len(e.Videos) == 0 {
			e.Helper, e.Named = a.who.ID, a.who.Name
		}
		if w.step != "" {
			e.Work(w.step, edits.Now, w.note, at)
		}
		e.Last = at.UnixMilli()
		if w.what != "" {
			e.Did(a.who.Name, w.what, at)
		}
		if v := e.On(w.timeline); v != nil && w.changed {
			v.Changed()
		}
		if more != nil {
			return more(e)
		}
		return nil
	})
	if long := func() *edits.Video { e, _ := a.edits.Get(e.ID); return e.Long() }(); long != nil && (w.timeline == long.Timeline || w.timeline == "") {
		a.redraw(e.ID)
	}
}

func (a asker) begin(n edits.Edit) (edits.Edit, bool) {
	e, err := a.edits.Start(n)
	return e, err == nil
}

// mayWork says no while the person has taken over, or before the AI has looked at what they did.
func (h *Hub) mayWork(project, timeline string) error {
	e, ok := h.edits.In(project)
	if !ok {
		return nil
	}
	if e.Paused {
		return mcp.Refusal(tookOver)
	}
	if v := e.On(timeline); v != nil && v.Stale {
		return mcp.Refusal("Nothing was done. The person has been working on this themself since you last looked. Read it again with premiere_timeline, keep what they did, and work from there.")
	}
	return nil
}

// readTimeline is called when an AI has read a timeline.
func (h *Hub) readTimeline(timeline string) {
	e, ok := h.edits.Now()
	if v := e.On(timeline); !ok || v == nil || !v.Stale {
		return
	}
	h.edits.Change(e.ID, func(e *edits.Edit) error {
		if v := e.On(timeline); v != nil {
			v.Stale = false
		}
		return nil
	})
}

// ---- Shorts and XMLs

func (a asker) premiereShort(ctx context.Context, args struct {
	Timeline string           `json:"timeline"`
	Name     string           `json:"name"`
	Length   float64          `json:"length"`
	Pieces   []premiere.Range `json:"pieces"`
}) (any, error) {
	name := short(args.Name, 60)
	if name == "" {
		return nil, mcp.Refusal("Give it a name.")
	}
	if len(args.Pieces) == 0 || len(args.Pieces) > mostPieces {
		return nil, mcp.Refusal(fmt.Sprintf("Give between 1 and %d pieces.", mostPieces))
	}
	const what = "make a short in Premiere"
	return a.change(ctx, args.Timeline, func(ctx context.Context, at premiere.Place, t premiere.Timeline) (any, error) {
		if off := args.Length - t.Length; off > 0.1 || off < -0.1 {
			return nil, mcp.Refusal(outOfDate(t.Length, args.Length))
		}
		out, err := goes("keep", args.Pieces, t.Length)
		if err != nil {
			return nil, err
		}
		left := t.Length
		for _, p := range out {
			left -= p.End - p.Start
		}
		if left > mostShort {
			return nil, mcp.Refusal(fmt.Sprintf("That's %s long. A short is three minutes at most.", clock(left)))
		}
		before, err := a.premiere.Project(ctx)
		if err != nil {
			return nil, premiereSays(err)
		}
		// A copy is cut down, and the tall one is made from that. Then the copy, which nobody asked for, goes.
		cut, err := a.premiere.Copy(ctx, at.Project, t.ID)
		if err == nil && slices.ContainsFunc(before.Timelines, func(old premiere.Timeline) bool { return old.ID == cut.ID }) {
			err = premiere.Failed("it didn't make a new timeline")
		}
		if err != nil {
			return a.did(what, nil, premiereSays(err))
		}
		on := premiere.Place{Project: at.Project, Timeline: cut.ID}
		var tall premiere.Timeline
		if err = a.premiere.Show(ctx, on); err == nil {
			if _, err = a.takeOut(ctx, on, out); err == nil {
				tall, err = a.premiere.Reframe(ctx, on, name, shortWide, shortHigh)
			}
		}
		if err != nil {
			return a.did(what, nil, mcp.Refusal(sentence(premiereSays(err))+" The timeline “"+short(cut.Name, 60)+"” may be left over from this. The person can delete it."))
		}
		wide := a.premiere.Delete(ctx, on)
		to := premiere.Place{Project: at.Project, Timeline: tall.ID}
		a.copiesMu.Lock()
		made := workCopy{ai: a.who.ID, project: at.Project, timeline: tall.ID}
		if i := slices.IndexFunc(a.copies, func(c workCopy) bool { return c.project == at.Project && c.timeline == t.ID && c.subtitled }); i >= 0 {
			made.subtitled, made.within = true, a.copies[i].within
		}
		a.copies = append(a.copies, made)
		a.copiesMu.Unlock()
		if p, err := a.premiere.Project(ctx); err == nil {
			for _, v := range p.Timelines {
				if v.ID == tall.ID && v.Length > 0 {
					left = v.Length
				}
			}
		}
		edit, id := "", ""
		a.worked(worked{project: at.Project, timeline: tall.ID, step: edits.Shorts, what: "Short: “" + name + "”, " + clock(left)}, func(e *edits.Edit) error {
			v, err := e.Add(edits.Short, name, tall.ID, left)
			if err == nil {
				edit, id = e.ID, v.ID
				n := 0
				for _, v := range e.Videos {
					if v.Kind == edits.Short {
						n++
					}
				}
				s := e.Steps[edits.Shorts]
				s.Note = fmt.Sprintf("%d so far", n)
				e.Steps[edits.Shorts] = s
			}
			return err
		})
		if id != "" {
			if a.premiere.Show(ctx, to) == nil {
				a.videoPicture(ctx, to, edit, id, left)
			}
		}
		said := object{"video": id, "timeline": tall.ID, "name": name, "seconds": round(left), "width": shortWide, "height": shortHigh,
			"next": "Look at it with premiere_look at a few moments, for heads out of the picture and graphics that are cut off. Then write its post with editor_post."}
		if made.within {
			said["check"] = "Its subtitles are part of the picture of the parts inside it, so the sides of them may be cut off. If they are, the person can delete the short: make it again from a copy of the part's own timeline, where the subtitles are on a track that fits itself to the shape."
		}
		if wide != nil {
			said["left_over"] = "A wide copy, “" + short(cut.Name, 60) + "”, couldn't be deleted. The person can."
		}
		return a.did(what, said, nil)
	})
}

func (a asker) premiereXML(ctx context.Context, args struct {
	Video string `json:"video"`
}) (any, error) {
	e, ok := a.edits.Now()
	v := e.Video(args.Video)
	if !ok || v == nil || v.Timeline == "" {
		return nil, mcp.Refusal("There's no video with that id that has a timeline in Premiere. They are in editor_status.")
	}
	return a.change(ctx, v.Timeline, func(ctx context.Context, at premiere.Place, t premiere.Timeline) (any, error) {
		const what = "save an XML from Premiere"
		if at.Project != e.File {
			return nil, mcp.Refusal("Another project is open in Premiere now.")
		}
		report, err := a.writeXML(ctx, e, *v)
		if err != nil {
			return a.did(what, nil, plainEditor(err))
		}
		now, _ := a.edits.Get(e.ID)
		out := object{"video": v.ID}
		if v := now.Video(v.ID); v != nil {
			out["file"] = v.XML
		}
		if report {
			out["check"] = "Premiere is showing a report of the effects an XML can't hold. Ask the person to close it: Premiere does nothing else until then."
		}
		a.worked(worked{project: at.Project, what: "XML of “" + v.Name + "”"}, nil)
		return a.did(what, out, nil)
	})
}

// plainEditor is what went wrong, for an AI, whichever part it came from.
func plainEditor(err error) error {
	var p edits.Problem
	if errors.As(err, &p) {
		return mcp.Refusal(string(p))
	}
	return premiereSays(err)
}
