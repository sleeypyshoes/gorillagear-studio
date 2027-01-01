package hub

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/edits"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
	"github.com/sleeypyshoes/gorillagear-studio/internal/timeline"
)

// Opening an edit in Premiere, for the button on the Editor page and for an AI alike. Each of Studio's projects has a Premiere
// project of its own, named after it, at the top of its folder. Studio makes it if there isn't one, opens it as a double click
// would, brings the edit in and puts its timeline on screen. Premiere can take minutes to start, so it is done by itself, and
// whoever asked looks in on it.

const (
	bringFor   = 10 * time.Minute
	waitToOpen = 4 * time.Minute  // for Premiere to start, and the project to load
	bringHolds = 40 * time.Second // how long an AI's call holds on
)

// ask is what is to be opened.
type bringAsk struct {
	project  string    // Studio's
	edit     string    // the one on the page, when a person pressed the button
	shoot    string    // the Premiere project of a single shoot, which has just been opened: it gets its subtitles
	whole    bool      // that is a whole project's, with a timeline for each part
	synced   *syncMade // what AnySync made of any footage, for an AI
	video    string    // one of that edit's, only to be looked at
	timeline string    // which that is
	open     bool      // into the project that is open in Premiere, not its own
	again    bool      // bring it in, even if it is there already
}

// brought is how it went.
type brought struct {
	project   string // Premiere's file
	new       bool   // which Studio made
	was       bool   // the edit was in it already
	timelines []premiere.Timeline
	main      premiere.Timeline
	backup    string
	by        string // the AI that first had those timelines brought in
	lines     int    // of subtitles that came with it
	unsure    int    // lines that were left out of them
	other     bool   // the project has timelines, but not those of the newest sync
	saved     bool
	wrong     error // why there are none, or not all
}

// bringing is one that is on its way, or that nobody has heard the end of.
type bringing struct {
	bringAsk
	by   string
	done chan struct{}

	mu    sync.Mutex
	say   string
	out   brought
	err   error
	ended time.Time
	told  bool
}

func (b *bringing) saying(say string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.say = say
}

func (b *bringing) over() bool {
	select {
	case <-b.done:
		return true
	default:
		return false
	}
}

// bring starts it. There is one at a time: Premiere has one screen.
func (h *Hub) bring(ask bringAsk, who *asker) (*bringing, error) {
	h.edit.bringMu.Lock()
	defer h.edit.bringMu.Unlock()
	if b := h.edit.bring; b != nil && !b.over() {
		return nil, edits.Problem("Something is being opened in Premiere already. Give it a minute.")
	}
	if !h.editing.TryLock() {
		return nil, edits.Problem(busyNow)
	}
	b := &bringing{bringAsk: ask, done: make(chan struct{}), say: "Opening Premiere"}
	if h.premiere.Running() {
		b.say = "Asking Premiere"
	}
	if who != nil {
		b.by = who.who.ID
	}
	h.edit.bring = b
	h.edit.busy.Store(true)
	go func() {
		defer close(b.done)
		defer h.editing.Unlock()
		defer h.edit.busy.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), bringFor)
		defer cancel()
		go func() {
			select {
			case <-h.closed:
				cancel()
			case <-ctx.Done():
			}
		}()
		out, err := h.bringIn(ctx, b, who)
		b.mu.Lock()
		b.out, b.err, b.ended = out, err, time.Now()
		b.mu.Unlock()
		if err != nil {
			log.Print("An edit wasn't opened in Premiere: ", err)
		} else if ask.edit != "" {
			h.redraw(ask.edit) // the person may have worked on it since it was last drawn
		}
	}()
	return b, nil
}

// premiereFile is a project's own Premiere project, whether it is there yet or not. One that work has been done in already
// stays the one.
func (h *Hub) premiereFile(p projects.Shown) (string, error) {
	if e, ok := h.edits.Of(p.ID); ok && workedIn(e) && isThere(e.File) {
		return e.File, nil
	}
	folder, err := h.projectFolder(p.ID)
	if err != nil {
		return "", err
	}
	name := fileName(p.Name, 100) + ".prproj"
	// One made before each editor had a folder of its own stays where it is: a second, empty one would only confuse
	if old := filepath.Join(folder, name); isThere(old) {
		return old, nil
	}
	in, err := editorFolder(folder, edits.Premiere)
	if err != nil {
		return "", err
	}
	return filepath.Join(in, name), nil
}

// workedIn says whether an edit's Premiere project holds something of it. Being open when it was started isn't enough.
func workedIn(e edits.Edit) bool {
	return e.App == edits.Premiere && e.File != "" && slices.ContainsFunc(e.Videos, func(v edits.Video) bool { return v.Timeline != "" })
}

// belongs says whether a Premiere project is one of this project's: its own, or one that is kept with it.
func (h *Hub) belongs(p projects.Shown, file string) bool {
	if own, err := h.premiereFile(p); err == nil && premiere.SamePath(own, file) {
		return true
	}
	in := func(folder string) bool {
		rel, err := filepath.Rel(folder, strings.TrimPrefix(file, `\\?\`))
		return folder != "" && err == nil && filepath.IsLocal(rel)
	}
	if in(h.projectFolderNow(p.ID)) {
		return true
	}
	_, dirs, err := h.projectNow(p.ID)
	if err != nil {
		return false
	}
	for _, part := range p.Parts {
		for _, rec := range part.Recordings {
			if in(dirs[rec.ID]) {
				return true
			}
		}
	}
	return false
}

// openPremiere has a project on screen in Premiere, however it finds things: closed, or open with another project.
func (h *Hub) openPremiere(ctx context.Context, file string) (premiere.Project, error) {
	named := "“" + strings.TrimSuffix(filepath.Base(file), ".prproj") + "”"
	if h.premiere.Running() {
		p, err := h.premiere.Project(ctx)
		var said premiere.Failed
		if err == nil && premiere.SamePath(p.Path, file) {
			return p, nil
		} else if err != nil && (!errors.As(err, &said) || said.Quiet()) { // it would only wait again, with a change half made
			return p, err
		}
		if err := h.premiere.Open(ctx, file); err != nil && !errors.As(err, &said) {
			return premiere.Project{}, err
		} else if p, err2 := h.premiere.Project(ctx); err2 == nil && premiere.SamePath(p.Path, file) {
			return p, nil
		} else if err != nil {
			return premiere.Project{}, err
		}
	} else if err := h.openFile(file); err != nil {
		return premiere.Project{}, edits.Problem("Nothing on this computer could open " + named + ". Is Premiere Pro installed?")
	}
	return h.onScreen(ctx, file)
}

// onScreen waits for a project that is being opened to be the one in front in Premiere.
func (h *Hub) onScreen(ctx context.Context, file string) (premiere.Project, error) {
	named := "“" + strings.TrimSuffix(filepath.Base(file), ".prproj") + "”"
	late, heard, there := time.After(waitToOpen), false, 0
	for {
		select {
		case <-ctx.Done():
			return premiere.Project{}, ctx.Err()
		case <-late:
			if !heard && !premiereRuns() {
				return premiere.Project{}, edits.Problem("Premiere was asked to open " + named + ", but it hasn’t started. Try opening Premiere yourself, then try again.")
			} else if !heard {
				return premiere.Project{}, edits.Problem(named + " was opened, but Studio can’t see into Premiere. Look for a message waiting on its screen, then try again.")
			}
			return premiere.Project{}, edits.Problem("Premiere is open, but " + named + " isn’t on its screen. Look for a message there, then try again.")
		case <-time.After(h.eachOpen):
		}
		if !h.premiere.Running() {
			continue
		}
		heard = true
		p, err := h.premiere.Project(ctx)
		if errors.Is(err, premiere.ErrMissing) || errors.Is(err, premiere.ErrNoNode) {
			return p, err
		}
		if err != nil || !premiere.SamePath(p.Path, file) {
			there = 0
			continue
		}
		if there++; there > 1 { // it says its name a moment before it has settled
			return p, nil
		}
	}
}

// bringIn does it all. Editing is held.
func (h *Hub) bringIn(ctx context.Context, b *bringing, who *asker) (brought, error) {
	if !h.premiere.On() {
		return brought{}, edits.Problem("Editing in Premiere is switched off. It’s in Settings, under Accounts and AI.")
	}
	if b.shoot != "" {
		return h.captionShoot(ctx, b.shoot, b.whole)
	}
	if b.synced != nil {
		return h.bringSynced(ctx, b, who)
	}
	if b.timeline != "" || b.project == "" { // it was started from a project of Premiere's
		return h.bringBack(ctx, b)
	}
	p, err := h.shownProject(b.project)
	if e, ok := h.edits.Get(b.edit); err != nil && ok && workedIn(e) { // it was deleted from Studio since
		return h.bringBack(ctx, b)
	} else if err != nil {
		return brought{}, err
	}
	xml, xmlErr := h.editFile(p)
	out, open := brought{}, premiere.Project{}
	if b.open {
		if open, err = h.premiere.Project(ctx); err != nil {
			return out, err
		}
		if open.Path == "" {
			return out, edits.Problem("No saved project is open in Premiere.")
		}
	} else {
		if file := premiereMade(p); file != "" && h.opensMade(p, b, who != nil) {
			return h.openMade(ctx, b, p, file, xml, who)
		}
		file, err := h.premiereFile(p)
		if err != nil {
			return out, err
		}
		if !isThere(file) {
			if xmlErr != nil {
				return out, xmlErr // an empty project is no use to anybody
			}
			b.saying("Making the Premiere project")
			err := premiere.NewProject(file, suite.Premiere(h.Dir))
			if err != nil && !errors.Is(err, fs.ErrExist) {
				log.Print(err)
				return out, edits.Problem("The Premiere project couldn’t be made. Is the disk full, or read-only?")
			}
			out.new = err == nil
		}
		b.saying("Opening Premiere")
		if open, err = h.openPremiere(ctx, file); err != nil {
			return out, err
		}
	}
	out.project = open.Path
	e, _ := h.edits.Of(p.ID)
	if !premiere.SamePath(e.File, open.Path) {
		e.Brought = nil
	}
	in := func(id string) (premiere.Timeline, bool) {
		i := slices.IndexFunc(open.Timelines, func(t premiere.Timeline) bool { return t.ID != "" && t.ID == id })
		if i < 0 {
			return premiere.Timeline{}, false
		}
		return open.Timelines[i], true
	}
	long := e.Long()
	if long != nil {
		out.main, out.was = in(long.Timeline)
	}
	if out.was && who != nil { // an AI asks for the edit that was made last, not only for what is there
		out.was = e.Brought != nil && xmlErr == nil && e.Brought.File == filepath.Base(xml) && e.Brought.Made == p.Edit.At
	}
	if out.was && !b.again {
		if e.Brought != nil {
			out.by = e.Brought.By
			for _, id := range e.Brought.Timelines {
				if t, ok := in(id); ok {
					out.timelines = append(out.timelines, t)
				}
			}
		}
		b.saying("Opening the timeline")
		return out, h.premiere.Show(ctx, premiere.Place{Project: open.Path, Timeline: out.main.ID})
	}
	if xmlErr != nil {
		return out, xmlErr
	}
	if who != nil {
		if err := h.mayWork(open.Path, ""); err != nil {
			return out, err
		}
	}
	name := short(filepath.Base(xml), 60)
	note := func(by string) func(e *edits.Edit) error {
		return func(e *edits.Edit) error {
			e.Brought = &edits.Brought{File: filepath.Base(xml), Made: p.Edit.At, By: by}
			for _, t := range out.timelines {
				e.Brought.Timelines = append(e.Brought.Timelines, t.ID)
			}
			_, err := e.Add(edits.Long, out.main.Name, out.main.ID, out.main.Length)
			return err
		}
	}
	keep := func(did, by string) error {
		if who != nil {
			who.worked(worked{project: open.Path, studio: p.ID, what: did}, note(by))
			return nil
		}
		err := h.edits.Change(b.edit, func(e *edits.Edit) error {
			e.File = open.Path
			e.Did("", did, time.Now())
			return note(by)(e)
		})
		if err == nil {
			h.redraw(b.edit)
		}
		return err
	}
	if e.Brought == nil && !b.again {
		if list := importedAlready(open.Timelines, xml); list != nil { // the person used File, Import
			out.was, out.by, out.timelines, out.main = true, "", list, mainOf(list, p.Name)
			if err := keep("Found “"+name+"” in Premiere already", ""); err != nil {
				return out, err
			}
			b.saying("Opening the timeline")
			return out, h.premiere.Show(ctx, premiere.Place{Project: open.Path, Timeline: out.main.ID})
		}
	}
	out.was, out.by = false, b.by
	if !out.new {
		b.saying("Backing up the project")
		if out.backup, err = h.premiere.Backup(ctx, open.Path); err != nil {
			return out, err
		}
	}
	b.saying("Bringing the edit in")
	if out.timelines, err = h.premiere.Import(ctx, open.Path, xml); err != nil {
		return out, notIn(err, open.Name, xml, len(open.Timelines) == 0, who != nil)
	}
	out.main = mainOf(out.timelines, p.Name)
	if who != nil {
		who.copiesMu.Lock()
		for _, t := range out.timelines {
			who.copies = append(who.copies, workCopy{ai: who.who.ID, project: open.Path, timeline: t.ID})
		}
		who.copiesMu.Unlock()
	}
	if err := keep("Brought “"+name+"” into Premiere", b.by); err != nil {
		return out, err
	}
	b.saying("Adding the subtitles")
	h.captionBrought(ctx, open.Path, &out, who)
	b.saying("Opening the timeline")
	if err := h.premiere.Show(ctx, premiere.Place{Project: open.Path, Timeline: out.main.ID}); err != nil {
		return out, err
	}
	if out.new { // so that it opens with the edit in it from now on
		if err := h.premiere.Save(ctx, open.Path); err != nil {
			log.Print("The new Premiere project wasn't saved: ", err)
		}
	}
	return out, nil
}

// opensMade says whether the finished Premiere project of an edit is the one to open: until the person has one they work in, and
// again when they ask for an edit that was made since.
func (h *Hub) opensMade(p projects.Shown, b *bringing, ai bool) bool {
	e, ok := h.edits.Of(p.ID)
	if !ok || !workedIn(e) || !isThere(e.File) {
		return true
	}
	return (b.again || ai) && e.Brought != nil && e.Brought.Made < p.Edit.At
}

// openMade opens a finished Premiere project that AnySync made of an edit. Nothing has to be brought in: it has the timelines already.
func (h *Hub) openMade(ctx context.Context, b *bringing, p projects.Shown, file, xml string, who *asker) (brought, error) {
	b.saying("Opening Premiere")
	untouched := asWritten(p, file)
	open, err := h.openPremiere(ctx, file)
	if err != nil {
		return brought{}, err
	}
	out := brought{project: open.Path, new: true, by: b.by}
	for _, t := range open.Timelines {
		if t.ID != "" {
			out.timelines = append(out.timelines, t)
		}
	}
	if len(out.timelines) == 0 {
		return out, edits.Problem("Premiere opened “" + filepath.Base(file) + "”, but there is nothing in it. Choose File, Import there, and pick " + xml + ".")
	}
	out.main = mainOf(out.timelines, p.Name)
	if i := slices.IndexFunc(out.timelines, func(t premiere.Timeline) bool { return t.Name == p.Name }); i >= 0 {
		out.main = out.timelines[i]
	}
	if who != nil {
		if err := h.mayWork(open.Path, ""); err != nil {
			return out, err
		}
		who.copiesMu.Lock()
		for _, t := range out.timelines {
			who.copies = append(who.copies, workCopy{ai: who.who.ID, project: open.Path, timeline: t.ID})
		}
		who.copiesMu.Unlock()
	}
	note := func(e *edits.Edit) error {
		e.Brought = &edits.Brought{File: filepath.Base(xml), Made: p.Edit.At, By: b.by}
		for _, t := range out.timelines {
			e.Brought.Timelines = append(e.Brought.Timelines, t.ID)
		}
		_, err := e.Add(edits.Long, out.main.Name, out.main.ID, out.main.Length)
		return err
	}
	did := "Opened “" + short(filepath.Base(file), 60) + "” in Premiere"
	if who != nil {
		who.worked(worked{project: open.Path, studio: p.ID, what: did}, note)
	} else if err := h.edits.Change(b.edit, func(e *edits.Edit) error {
		e.File = open.Path
		e.Did("", did, time.Now())
		return note(e)
	}); err != nil {
		return out, err
	} else {
		h.redraw(b.edit)
	}
	if untouched { // Premiere can't say whether a timeline has subtitles, so one that was saved since is left as it is
		b.saying("Adding the subtitles")
		all := out.timelines
		out.timelines = withWords(all)
		h.captionBrought(ctx, open.Path, &out, who)
		out.timelines = all
	}
	b.saying("Opening the timeline")
	if err := h.premiere.Show(ctx, premiere.Place{Project: open.Path, Timeline: out.main.ID}); err != nil {
		return out, err
	}
	if out.lines > 0 {
		if err := h.premiere.Save(ctx, open.Path); err != nil {
			log.Print("The Premiere project wasn't saved with its subtitles: ", err)
		}
	}
	return out, nil
}

// importedAlready finds an edit's timelines in a project when the person has brought its file in themselves: every one of them has to be
// there, by name and as long.
func importedAlready(open []premiere.Timeline, xml string) []premiere.Timeline {
	want, err := timeline.Names(xml)
	if err != nil || len(want) == 0 {
		return nil
	}
	list := []premiere.Timeline{}
	for _, w := range want {
		i := slices.IndexFunc(open, func(t premiere.Timeline) bool {
			return t.ID != "" && t.Name == w.Name && math.Abs(t.Length-w.Seconds) < 1 && !slices.ContainsFunc(list, func(had premiere.Timeline) bool { return had.ID == t.ID })
		})
		if i < 0 {
			return nil
		}
		list = append(list, open[i])
	}
	return list
}

// notIn is what to say when Premiere wouldn't take an edit. The project is on its screen, and mustn't pass for the result.
func notIn(err error, project, xml string, empty, ai bool) error {
	var said premiere.Failed
	if !errors.As(err, &said) || said.Quiet() {
		return err
	}
	log.Print("Premiere didn't bring “", xml, "” in: ", err)
	project = "“" + strings.TrimSuffix(project, ".prproj") + "”"
	say := project + " is open in Premiere, but the edit isn’t in it"
	if empty {
		say = project + " is open in Premiere, but it’s empty: the edit isn’t in it"
	}
	again := "press the button here again"
	if ai {
		again = "call premiere_open_edit again"
	}
	say += ". Premiere didn’t bring the file in. In Premiere, choose File, Import, and pick " + xml + ". Then " + again + ", and Studio goes on from there."
	if ai {
		say += " Tell the person this. Premiere said: " + clean(said.Error())
	}
	return edits.Problem(say)
}

// captionBrought gives an edit that was just brought in its subtitles, and notes which timelines have them. An edit without
// them is still an edit, so nothing stops here.
func (h *Hub) captionBrought(ctx context.Context, project string, out *brought, who *asker) {
	list, lines, err := h.caption(ctx, project, out.timelines)
	out.lines, out.wrong = lines, err
	own, inside := []string{}, []string{}
	for _, c := range list {
		out.unsure += c.unsure
		if len(c.lines) > 0 {
			own = append(own, c.timeline.ID)
		}
		if c.inside {
			inside = append(inside, c.timeline.ID)
		}
	}
	if len(own) == 0 {
		return
	}
	if who != nil {
		who.copiesMu.Lock()
		for i, c := range who.copies {
			if c.project == project && (slices.Contains(own, c.timeline) || slices.Contains(inside, c.timeline)) {
				who.copies[i].subtitled, who.copies[i].within = true, slices.Contains(inside, c.timeline)
			}
		}
		who.copiesMu.Unlock()
	}
	e, ok := h.edits.In(project)
	if !ok {
		return
	}
	if err := h.edits.Change(e.ID, func(e *edits.Edit) error {
		if e.Brought != nil {
			b := *e.Brought
			b.Subtitled, b.Inside = own, inside
			e.Brought = &b
		}
		if lines == 0 {
			return nil
		}
		by := ""
		if who != nil {
			by = who.who.Name
		}
		e.Did(by, fmt.Sprintf("Subtitles, %d lines", lines), time.Now())
		return nil
	}); err != nil {
		log.Print(err)
	}
}

// subtitles tells an AI about those that came in with an edit.
func (b brought) subtitles() string {
	say := "None: nothing is known of what is said here. premiere_listen can listen to it, and premiere_subtitles adds them."
	if b.lines > 0 {
		say = fmt.Sprintf("%d are on already, each timeline with its own. The whole video shows the ones on the parts inside it, so don't add any there. Check the words with premiere_words, and tell the person about any that look misheard. After a cut they may be out of step.", b.lines)
	}
	if b.unsure > 0 {
		say += fmt.Sprintf(" %d lines were left out, as they are cut into and it isn't known which of their words are left.", b.unsure)
	}
	if b.wrong != nil {
		say = fmt.Sprintf("%d were added, then it went wrong: %s Ask the person to look.", b.lines, sentence(premiereSays(b.wrong)))
	}
	return say
}

// bringBack opens the Premiere project that an edit is in, when Studio has no project of its own for it.
func (h *Hub) bringBack(ctx context.Context, b *bringing) (brought, error) {
	e, _ := h.edits.Get(b.edit)
	if e.File == "" || !isThere(e.File) {
		return brought{}, edits.Problem("This edit’s Premiere project has moved or gone.")
	}
	open, err := h.openPremiere(ctx, e.File)
	if err != nil {
		return brought{}, err
	}
	out := brought{project: open.Path, was: true}
	b.saying("Opening the timeline")
	if b.timeline != "" {
		if !slices.ContainsFunc(open.Timelines, func(t premiere.Timeline) bool { return t.ID == b.timeline }) {
			return out, edits.Problem("That one isn’t in the Premiere project any more.")
		}
		return out, h.premiere.Show(ctx, premiere.Place{Project: open.Path, Timeline: b.timeline})
	}
	if v := e.Long(); v != nil && v.Timeline != "" {
		return out, h.premiere.Show(ctx, premiere.Place{Project: open.Path, Timeline: v.Timeline})
	}
	return out, nil
}

// mainOf is the timeline with the whole video on it: the longest. With one part, that part's own is as long.
func mainOf(list []premiere.Timeline, project string) premiere.Timeline {
	best := list[0]
	for _, t := range list[1:] {
		if t.Length > best.Length+0.01 || t.Length > best.Length-0.01 && !strings.HasPrefix(best.Name, project) && strings.HasPrefix(t.Name, project) {
			best = t
		}
	}
	return best
}

// editFile is a project's finished edit, as a file to bring in.
func (h *Hub) editFile(p projects.Shown) (string, error) {
	if p.Edit == nil {
		return "", edits.Problem("This project’s parts haven’t been put together as one edit yet. Make it on the Projects page first.")
	}
	if file := filepath.Join(p.Edit.Folder, p.Edit.File); isThere(file) {
		return file, nil
	}
	return "", edits.Problem("This project’s edit isn’t on this machine any more. Make it again on the Projects page.")
}

// ---- For the page

// openState is what the page needs for its button.
type openState struct {
	Can     bool   `json:"can"`               // there is something to open
	Newer   string `json:"newer,omitempty"`   // an edit that was made since the one that was brought in
	Say     string `json:"say,omitempty"`     // what is being done now
	Problem string `json:"problem,omitempty"` // how the last one ended
	Done    bool   `json:"done,omitempty"`    // it is on the screen now
	Video   string `json:"video,omitempty"`   // which of the videos that was about
}

func (h *Hub) openState(e edits.Edit) *openState {
	st := &openState{Can: isThere(e.File) && (e.Project == "" || workedIn(e))}
	if e.Project != "" {
		if p, err := h.shownProject(e.Project); err == nil {
			if file, err := h.editFile(p); err == nil {
				if st.Can && e.Brought != nil && e.Brought.Made < p.Edit.At {
					st.Newer = filepath.Base(file)
				}
				st.Can = true
			}
		}
	}
	h.edit.bringMu.Lock()
	b := h.edit.bring
	h.edit.bringMu.Unlock()
	if b == nil || b.edit != e.ID && (b.project == "" || b.project != e.Project) {
		return st
	}
	over := b.over()
	b.mu.Lock()
	defer b.mu.Unlock()
	st.Video = b.video
	if !over {
		st.Say = b.say
	} else if b.err == nil {
		st.Done = b.by == "" && time.Since(b.ended) < 8*time.Second
		if b.by == "" && b.out.wrong != nil {
			st.Problem = "The edit is in Premiere, but its subtitles aren’t all there. Look at it in Premiere."
		}
	} else if b.err != nil && b.by == "" {
		st.Problem = editorProblem(b.err).Error()
	}
	return st
}

// ---- For an AI

type premiereAsk struct {
	Project string `json:"project"`
	Into    string `json:"into"`
	Sure    bool   `json:"they_said_yes"`
	Again   bool   `json:"again"`
}

func (a asker) premiereOpenEdit(ctx context.Context, args premiereAsk) (any, error) {
	id := a.studioID(ctx, args.Project)
	a.edit.bringMu.Lock()
	b := a.edit.bring
	a.edit.bringMu.Unlock()
	if b != nil && b.project == id && b.by == a.who.ID && b.untold() {
		return a.broughtIn(ctx, b) // it asked before, and Premiere was still starting
	}
	p, err := a.shownProject(id)
	if err != nil {
		return nil, plainEditor(err)
	}
	if _, err := a.editFile(p); err != nil {
		return nil, mcp.Refusal(strings.Replace(err.Error(), "on the Projects page", "with make_edit", 1))
	}
	want := bringAsk{project: id, open: args.Into == "open", again: args.Again}
	where, note := "", "In a Premiere project of its own, beside the footage. Anything already in it isn’t changed."
	if want.open {
		open, err := a.premiere.Project(ctx)
		switch {
		case err != nil:
			return nil, premiereSays(err)
		case open.Path == "":
			return nil, mcp.Refusal("No saved project is open in Premiere. Leave into out, and the edit gets a Premiere project of its own.")
		case !args.Sure && !a.belongs(p, open.Path):
			return nil, mcp.Refusal("The project open in Premiere is “" + short(open.Name, 60) + "”, which isn't part of “" + short(p.Name, 60) + "”. Nothing was done. Ask the person which they want: the edit in a Premiere project of its own, which is usual, or in that one. Then leave into out, or pass they_said_yes.")
		}
		where = open.Path
		note = "Into the project “" + short(open.Name, 60) + "”. Its file is backed up first, as you last saved it. The edit comes in as new timelines, and nothing that is there is changed."
	}
	what := "open the edit “" + short(p.Edit.File, 60) + "” in Premiere"
	return a.wait("premiere edit "+where+" "+id+" "+p.Edit.File, what, note, func(ctx context.Context) (any, error) {
		if where != "" {
			if now, err := a.premiere.Project(ctx); err != nil || now.Path != where {
				return nil, mcp.Refusal("Another project is open in Premiere now. Nothing was done.")
			}
		}
		b, err := a.bring(want, &a)
		if err != nil {
			return nil, plainEditor(err)
		}
		return a.broughtIn(ctx, b)
	})
}

func (b *bringing) untold() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return !b.told
}

// broughtIn waits for it a while, then says how far it has got.
func (a asker) broughtIn(ctx context.Context, b *bringing) (any, error) {
	select {
	case <-b.done:
	case <-ctx.Done():
	case <-time.After(bringHolds):
	}
	if !b.over() {
		b.mu.Lock()
		defer b.mu.Unlock()
		return object{"state": "opening", "now": b.say, "next": "Premiere can take a few minutes to start. Call premiere_open_edit again with the same project to go on."}, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.told = true
	if b.err != nil {
		return nil, plainEditor(b.err)
	}
	out := b.out
	mine := !out.was || out.by == a.who.ID
	if out.was && mine { // Studio may have been closed since
		a.copiesMu.Lock()
		for _, t := range out.timelines {
			c := workCopy{ai: a.who.ID, project: out.project, timeline: t.ID}
			c.subtitled, c.within = a.subtitledIn(c.project, c.timeline)
			if !slices.ContainsFunc(a.copies, func(o workCopy) bool { return o.ai == c.ai && o.project == c.project && o.timeline == c.timeline }) {
				a.copies = append(a.copies, c)
			}
		}
		a.copiesMu.Unlock()
	}
	list := []object{}
	for _, t := range out.timelines {
		list = append(list, object{"timeline": t.ID, "name": t.Name, "seconds": t.Length, "whole_video": t.ID == out.main.ID})
	}
	said := object{"state": "done", "file": out.project, "on_screen": out.main.ID, "timelines": list, "new_project": out.new}
	if out.backup != "" {
		said["backup"] = out.backup
	}
	switch {
	case !mine:
		said["next"] = "This edit was in the project already, brought in by the person or another AI, so none of it is yours to change. Use premiere_copy_timeline to work on a copy."
	case out.was:
		said["next"] = "This edit was in the project already, so nothing was brought in again. The timelines are yours to edit, but the person may have worked on them: read each one first. To bring in a fresh one as well, pass again."
	default:
		said["next"] = "These are yours to edit. The one with whole_video holds all of it, with each part's own timeline inside it: to change what is in a part, work on that part's timeline."
	}
	if !out.was {
		said["subtitles"] = out.subtitles()
	}
	return said, nil
}

func (a asker) premiereShow(ctx context.Context, args struct {
	Timeline string `json:"timeline"`
}) (any, error) {
	if !a.editing.TryLock() {
		return nil, mcp.Refusal("Premiere is still busy with the last change. Wait a minute.")
	}
	defer a.editing.Unlock()
	p, err := a.premiere.Project(ctx)
	if err != nil {
		return nil, premiereSays(err)
	}
	i := slices.IndexFunc(p.Timelines, func(t premiere.Timeline) bool { return t.ID != "" && t.ID == args.Timeline })
	if i < 0 {
		return nil, mcp.Refusal("There's no timeline with that id in the open project. They are in premiere_project.")
	}
	if p.Path == "" {
		return nil, mcp.Refusal("The project hasn't been saved yet. Ask the person to save it first.")
	}
	sure, err := a.premiere.Tab(ctx, premiere.Place{Project: p.Path, Timeline: args.Timeline})
	if err != nil {
		return nil, premiereSays(err)
	}
	if !sure {
		return object{"name": p.Timelines[i].Name, "on_screen": "not confirmed", "next": "It was the active timeline already, and Premiere didn't confirm that it's open. Ask the person if they can see it. If not, they can double-click it in Premiere's Project panel."}, nil
	}
	return object{"on_screen": args.Timeline, "name": p.Timelines[i].Name}, nil
}
