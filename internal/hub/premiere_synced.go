package hub

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/edits"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Opening what AnySync made of any footage in Premiere, for an AI. AnySync leaves a Premiere project in the footage's folder
// and the timelines in a file beside it. The project is mostly an empty one, so the timelines are brought in when it is opened.

// syncMade is what AnySync left of one shoot or one day.
type syncMade struct {
	dir     string
	project string // the Premiere project, which may not be there yet
	xml     string // the timelines to bring in, or "" when there is no file of them
	shoot   bool   // one of Studio's own, which may have subtitles
	again   bool   // bring them in, whatever is in it
}

func (h *Hub) premiereSyncedTool(a asker) mcp.Tool {
	return mcp.Tool{Name: "premiere_open_sync", Title: "Open synced footage in Premiere", Required: []string{"shoot"}, Risky: true,
		Description: "Open what AnySync made of a shoot or of any folder of footage in Premiere Pro, with its timelines in it. It needn't be a Studio project, and Premiere needn't be open. The Premiere project AnySync made is opened, or one is made if there is none, and the synced timelines are brought in if the project is empty. Nothing that is in it already is changed. The footage has to be synced first, with sync_shoot or in AnySync. For the finished edit of a Studio project use premiere_open_edit.",
		Input: object{"shoot": text(shootOrFolder + ". Or the full path of one .prproj or .xml file that AnySync made, for a folder with several"),
			"again": object{"type": "boolean", "description": "true to bring the synced timelines in, as new ones, when there are others in the project already, such as after it was synced again"}},
		Do: withArgs(a.premiereOpenSync)}
}

// notTimelines are files beside AnySync's timelines that aren't for bringing into Premiere.
var notTimelines = []string{" - audition.xml", " multicam.xml", " cuts for resolve.xml"}

// madeBy finds what there is for Premiere in a folder. Each day's own are told apart by their names, as some people keep several in
// one folder.
func (a asker) madeBy(what string) (syncMade, error) {
	path := strings.Trim(strings.TrimSpace(what), `"`)
	ext := strings.ToLower(filepath.Ext(path))
	if i, err := os.Stat(path); err == nil && filepath.IsAbs(path) && i.Mode().IsRegular() {
		path = filepath.Clean(path)
		home := filepath.Dir(filepath.Dir(path)) // above Premiere or XML
		if ext == ".xml" && strings.EqualFold(filepath.Base(home), "SYNCS") {
			home = filepath.Dir(home)
		}
		if ext != ".prproj" && ext != ".xml" {
			return syncMade{}, mcp.Refusal("That file isn't a Premiere project or a timeline that AnySync made. Give the footage's folder.")
		}
		if !forFootage(home) || insideOf(a.Dir, path) {
			return syncMade{}, mcp.Refusal("That file isn't in a folder of footage.")
		}
		projects, files := forPremiere(home)
		if ext == ".prproj" {
			return syncMade{dir: home, project: path, xml: madeWith(path, files)}, nil
		}
		if !slices.ContainsFunc(files, func(f string) bool { return samePlace(f, path) }) {
			return syncMade{}, mcp.Refusal("That isn't one of AnySync's timelines for Premiere. They are in the XML folder inside SYNCS, in the footage's folder.")
		}
		return syncMade{dir: home, project: projectFor(home, path, projects, files), xml: path}, nil
	}

	s, loose, err := a.toWorkOn(what)
	if err != nil {
		return syncMade{}, err
	}
	projects, files := forPremiere(s.Dir)
	if !loose {
		out := syncMade{dir: s.Dir, project: s.Edit, shoot: true}
		// PiPrompter's has every timeline in it, and AnySync's is everything in sync
		for _, ending := range []string{" - premiere.xml", " synced.xml"} {
			if i := slices.IndexFunc(files, func(f string) bool { return strings.HasSuffix(strings.ToLower(f), ending) }); i >= 0 && out.xml == "" {
				out.xml = files[i]
			}
		}
		if !strings.EqualFold(filepath.Ext(out.project), ".prproj") {
			out.project = filepath.Join(s.Dir, "Premiere", fileName(s.Name, 100)+".prproj")
		}
		if out.xml == "" && !isThere(out.project) {
			return out, errNotSynced
		}
		return out, nil
	}
	switch {
	case len(files) == 1:
		return syncMade{dir: s.Dir, project: projectFor(s.Dir, files[0], projects, files), xml: files[0]}, nil
	case len(files) == 0 && len(projects) == 1:
		return syncMade{dir: s.Dir, project: projects[0]}, nil
	case len(files)+len(projects) == 0:
		return syncMade{}, errNotSynced
	}
	all := files
	if len(all) == 0 {
		all = projects
	}
	return syncMade{}, mcp.Refusal("There is more than one in that folder. Call this again with the full path of the one the person means: " + strings.Join(all[:min(len(all), 20)], ", "))
}

const errNotSynced = mcp.Refusal("AnySync hasn't made any timelines for Premiere there yet. Sync it first with sync_shoot, which makes them, and wait until sync_progress says it has finished.")

// forPremiere lists the Premiere projects in a folder's Premiere folder, the newest first, and the timelines that can be brought in.
func forPremiere(dir string) (projects, files []string) {
	for _, f := range shoots.Timelines(dir) {
		name := strings.ToLower(filepath.Base(f))
		switch {
		case strings.HasSuffix(name, ".prproj"):
			projects = append(projects, f)
		case strings.HasSuffix(name, ".xml") && !strings.EqualFold(filepath.Base(filepath.Dir(f)), "DaVinci Resolve") &&
			!slices.ContainsFunc(notTimelines, func(end string) bool { return strings.HasSuffix(name, end) }):
			files = append(files, f)
		}
	}
	at := func(f string) time.Time {
		if i, err := os.Stat(f); err == nil {
			return i.ModTime()
		}
		return time.Time{}
	}
	slices.SortStableFunc(projects, func(a, b string) int { return at(b).Compare(at(a)) })
	return projects, files
}

// madeWith is the file of timelines a Premiere project was made with: by the same name, or by the name without the number that
// AnySync puts after it when there was one already.
func madeWith(project string, files []string) string {
	name := stem(project)
	if i := slices.IndexFunc(files, func(f string) bool { return strings.EqualFold(stem(f), name) }); i >= 0 {
		return files[i]
	}
	short := strings.TrimRight(name, "0123456789")
	if short == name || !strings.HasSuffix(short, " ") {
		return ""
	}
	if i := slices.IndexFunc(files, func(f string) bool { return strings.EqualFold(stem(f), strings.TrimSpace(short)) }); i >= 0 {
		return files[i]
	}
	return ""
}

func stem(file string) string {
	return strings.TrimSuffix(strings.TrimSuffix(filepath.Base(file), filepath.Ext(file)), " synced")
}

// projectFor is the other way round: the newest project that has something in it, or else an empty one, or else the name of one to
// make.
func projectFor(dir, file string, projects, files []string) string {
	its := slices.DeleteFunc(slices.Clone(projects), func(p string) bool { return madeWith(p, files) != file })
	if i := slices.IndexFunc(its, func(p string) bool { return !shoots.Blank(p) }); i >= 0 {
		return its[i]
	}
	if len(its) > 0 {
		return its[0]
	}
	return filepath.Join(dir, "Premiere", stem(file)+".prproj")
}

func (a asker) premiereOpenSync(ctx context.Context, args struct {
	Shoot string `json:"shoot"`
	Again bool   `json:"again"`
}) (any, error) {
	want, err := a.madeBy(args.Shoot)
	if err != nil {
		return nil, err
	}
	want.again = args.Again
	a.edit.bringMu.Lock()
	b := a.edit.bring
	a.edit.bringMu.Unlock()
	if b != nil && b.synced != nil && samePlace(b.synced.project, want.project) && b.by == a.who.ID && b.untold() {
		return a.syncOpened(ctx, b) // it asked before, and Premiere was still starting
	}
	if a.syncJobs.has(want.dir) {
		return nil, errAtWork
	}
	if want.again && want.xml == "" {
		return nil, mcp.Refusal("There is no file of AnySync's timelines beside that project to bring in. Leave again out to open it as it is.")
	}
	what := "open the synced footage “" + short(stem(want.project), 60) + "” in Premiere"
	key := "premiere sync " + want.project
	if want.again {
		key += " again"
	}
	return a.wait(key, what, "Its timelines are brought in if the project is empty. Nothing already in it is changed.", func(ctx context.Context) (any, error) {
		b, err := a.bring(bringAsk{synced: &want}, &a)
		if err != nil {
			return nil, plainEditor(err)
		}
		return a.syncOpened(ctx, b)
	})
}

// bringSynced opens it and sees to it that the timelines are in it. Editing is held.
func (h *Hub) bringSynced(ctx context.Context, b *bringing, who *asker) (brought, error) {
	s, out := b.synced, brought{}
	blank := shoots.Blank(s.project)
	untouched := s.shoot && justMade(s.project, s.dir)
	if !isThere(s.project) {
		b.saying("Making the Premiere project")
		if err := os.MkdirAll(filepath.Dir(s.project), 0o755); err != nil {
			log.Print(err)
			return out, errNoProject
		}
		err := premiere.NewProject(s.project, suite.Premiere(h.Dir))
		if err != nil && !errors.Is(err, fs.ErrExist) {
			log.Print(err)
			return out, errNoProject
		}
		out.new, blank = err == nil, err == nil
	}
	b.saying("Opening Premiere")
	open, err := h.openPremiere(ctx, s.project)
	if err != nil {
		return out, err
	}
	out.project = open.Path
	empty := len(open.Timelines) == 0
	blank = blank && empty // somebody may have work in it that isn't saved yet
	show := func(id string) error {
		b.saying("Opening the timeline")
		return h.premiere.Show(ctx, premiere.Place{Project: open.Path, Timeline: id})
	}
	if !empty && !s.again {
		out.was, out.timelines = true, open.Timelines
		if s.xml != "" {
			if list := importedAlready(open.Timelines, s.xml); list != nil {
				out.timelines = list
			} else {
				out.other = true
			}
		}
		if untouched {
			return h.withCaptions(ctx, s.project, out)
		}
		if out.other || s.xml == "" { // it isn't known which of them the person wants to see
			if open.Active != nil {
				out.main.ID = open.Active.ID
			}
			return out, nil
		}
		out.main = mainOf(out.timelines, stem(s.xml))
		return out, show(out.main.ID)
	}
	if s.xml == "" {
		return out, edits.Problem("“" + stem(s.project) + "” is open in Premiere, but there is nothing in it, and there is no file of AnySync’s timelines to bring in. Sync the footage again.")
	}
	if who != nil {
		if err := h.mayWork(open.Path, ""); err != nil {
			return out, err
		}
	}
	if !blank {
		b.saying("Backing up the project")
		if out.backup, err = h.premiere.Backup(ctx, open.Path); err != nil {
			return out, err
		}
	}
	b.saying("Bringing the timelines in")
	if out.timelines, err = h.premiere.Import(ctx, open.Path, s.xml); err != nil {
		err = notIn(err, open.Name, s.xml, empty, who != nil)
		var said edits.Problem
		if errors.As(err, &said) {
			err = edits.Problem(strings.ReplaceAll(err.Error(), "premiere_open_edit", "premiere_open_sync"))
		}
		return out, err
	}
	out.main = mainOf(out.timelines, stem(s.xml))
	if s.shoot && empty {
		main := out.main
		if out, err = h.withCaptions(ctx, s.project, out); err != nil {
			return out, err
		}
		out.main = main
	}
	if err := show(out.main.ID); err != nil {
		return out, err
	}
	if blank { // nobody's work is in it yet, and it opens with the timelines in it from now on
		if err := h.premiere.Save(ctx, open.Path); err != nil {
			log.Print("The Premiere project of a sync wasn't saved: ", err)
		} else {
			out.saved = true
		}
	}
	return out, nil
}

const errNoProject = edits.Problem("The Premiere project couldn’t be made. Is the disk full, or read-only?")

// withCaptions adds the subtitles of a shoot filmed with PiPrompter. A shoot without them is still open, so nothing stops here.
func (h *Hub) withCaptions(ctx context.Context, project string, out brought) (brought, error) {
	got, err := h.captionShoot(ctx, project, false)
	out.lines, out.wrong = got.lines, got.wrong
	return out, err
}

// syncOpened waits for it a while, then says how far it has got.
func (a asker) syncOpened(ctx context.Context, b *bringing) (any, error) {
	select {
	case <-b.done:
	case <-ctx.Done():
	case <-time.After(bringHolds):
	}
	over := b.over()
	b.mu.Lock()
	defer b.mu.Unlock()
	if !over {
		return object{"state": "opening", "now": b.say, "next": "Premiere can take a few minutes to start. Call premiere_open_sync again with the same shoot to go on."}, nil
	}
	b.told = true
	if b.err != nil {
		return nil, plainEditor(b.err)
	}
	out := b.out
	list := []object{}
	for _, t := range out.timelines {
		list = append(list, object{"timeline": t.ID, "name": t.Name, "seconds": t.Length})
	}
	said := object{"state": "done", "file": out.project, "timelines": list, "new_project": out.new, "brought_in": !out.was, "saved": out.saved}
	if out.main.ID != "" {
		said["on_screen"] = out.main.ID
	}
	if out.backup != "" {
		said["backup"] = out.backup
	}
	if out.lines > 0 {
		said["subtitles"] = out.lines
	}
	if out.wrong != nil {
		said["subtitles_problem"] = sentence(premiereSays(out.wrong))
	}
	next := "premiere_clips shows where every clip is, to check against AnySync's report in the Reports folder. These timelines are the person's: to change one, work on a copy with premiere_copy_timeline."
	if out.other {
		next = "The project has timelines in it, but not the ones from the newest sync. It may be somebody's edit, so nothing was brought in. To add the newest ones beside them, call this again with again. " + next
	}
	said["next"] = next
	return said, nil
}
