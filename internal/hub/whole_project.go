package hub

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
	"github.com/sleeypyshoes/gorillagear-studio/internal/timeline"
)

// A project with pictures has its edit made by AnySync: a finished Premiere project where each part is a timeline cut from its own
// multicam, and beside it the same edit as a plain timeline to import. Premiere wouldn't load the parts' own timelines joined
// as one file, which is what is made without AnySync.

// wholeSince is the first AnySync that makes a whole project's files when asked.
const wholeSince = "0.29.0"

var mostWhole = 15 * time.Minute // for AnySync to make them, after which the edit is made without it. Shorter in tests

// wholeMaker is how to start AnySync for it, or nil if it isn't here or is too old.
func (h *Hub) wholeMaker(ctx context.Context) []string {
	a, ok := find(h.Apps(ctx), "anysync")
	if !ok || !a.Installed || len(a.Launch) == 0 || a.Version == "" || older(a.Version, wholeSince) {
		return nil
	}
	return a.Launch
}

// wholeFiles are what AnySync made, by their names in the folder.
type wholeFiles struct {
	premiere string // the finished project, or "" for a Premiere it can't make one for
	plain    string // the timeline to import
	notes    []string
}

// makeWhole has AnySync make the files of a project's edit in a folder. used are the recordings that are in the edit.
func (h *Hub) makeWhole(ctx context.Context, name string, picked []chosen, dirs map[string]string, used []string, flat timeline.Flat, folder string, whole bool) (wholeFiles, error) {
	none := wholeFiles{}
	launch := h.wholeMaker(ctx)
	if launch == nil {
		return none, errNoAnySync
	}
	pictures := map[string]bool{}
	for _, s := range h.recordings() {
		pictures[s.Dir] = hasPictures(s)
	}
	p := syncProject{Name: name, Pictures: true, Parts: []syncPart{}}
	for _, part := range picked {
		to := syncPart{ID: part.ID, Name: part.Name, Kind: part.Kind, Number: part.number, Recordings: []syncRecording{}}
		for _, rec := range part.Recordings {
			if dir := dirs[rec.ID]; dir != "" && slices.Contains(used, dir) {
				to.Recordings = append(to.Recordings, syncRecording{ID: rec.ID, Name: rec.Name, Started: rec.Started, Dir: dir, Status: rec.Status, Pictures: pictures[dir], Edited: true})
			}
		}
		if whole || len(to.Recordings) > 0 {
			p.Parts = append(p.Parts, to)
		}
	}
	data, err := json.Marshal(object{"project": p, "flat": flat, "dir": folder, "editors": []string{"premiere", "resolve"}})
	if err != nil {
		return none, err
	}
	job, err := os.CreateTemp("", "studio-edit-*.json")
	if err != nil {
		return none, err
	}
	defer os.Remove(job.Name())
	_, err = job.Write(data)
	if err = errors.Join(err, job.Close()); err != nil {
		return none, err
	}
	args := append(slices.Clone(launch[1:]), "--project", job.Name())
	if year := suite.Premiere(h.Dir); year != 0 {
		args = append(args, "--premiere-year", strconv.Itoa(year))
	}
	type answer struct {
		line string
		err  error
	}
	said := make(chan answer, 1)
	go func() {
		line, err := h.last(launch[0], args...)
		said <- answer{line, err}
	}()
	var got answer
	select {
	case got = <-said:
	case <-ctx.Done():
		return none, ctx.Err()
	case <-time.After(mostWhole):
		return none, errors.New("AnySync was taking too long")
	}
	var made struct {
		Result   string   `json:"result"`
		Notes    []string `json:"notes"`
		Files    []string `json:"files"`
		Premiere string   `json:"premiere"`
	}
	if err := json.Unmarshal([]byte(got.line), &made); err != nil {
		return none, errors.Join(errors.New("AnySync didn't say what it made"), got.err)
	}
	if made.Result == "stopped" {
		return none, errors.New("AnySync stopped: " + strings.Join(made.Notes, " "))
	}
	out := wholeFiles{notes: made.Notes}
	for _, f := range made.Files {
		if strings.EqualFold(filepath.Ext(f), ".xml") && isThere(filepath.Join(folder, filepath.Base(f))) {
			out.plain = filepath.Base(f)
			break
		}
	}
	if out.plain == "" {
		return none, errors.New("AnySync made no timeline")
	}
	if made.Premiere != "" && isThere(filepath.Join(folder, filepath.Base(made.Premiere))) {
		out.premiere = filepath.Base(made.Premiere)
	}
	return out, nil
}

// takesAWhile says whether a project's next edit is one that AnySync makes, and the parts in it.
func (h *Hub) takesAWhile(id string, fresh bool) []string {
	if h.wholeMaker(context.Background()) == nil {
		return nil
	}
	p, dirs, err := h.projectNow(id)
	if err != nil {
		return nil
	}
	pictures := map[string]bool{}
	for _, s := range h.recordings() {
		pictures[s.Dir] = hasPictures(s)
	}
	names, any := []string{}, false
	for _, part := range choose(p, fresh || p.Edit == nil) {
		here := false
		for _, rec := range part.Recordings {
			dir := dirs[rec.ID]
			here = here || dir != ""
			any = any || dir != "" && pictures[dir]
		}
		if here {
			names = append(names, part.Name)
		}
	}
	if !any {
		return nil
	}
	return names
}

// premiereMade is the finished Premiere project of a project's whole edit, or "" if there is none.
func premiereMade(p projects.Shown) string {
	if p.Edit == nil || p.Edit.Premiere == "" || p.Edit.Added {
		return ""
	}
	if file := filepath.Join(p.Edit.Folder, p.Edit.Premiere); isThere(file) {
		return file
	}
	return ""
}

func logWhole(err error) {
	if !errors.Is(err, errNoAnySync) {
		log.Print("AnySync couldn't make the whole edit, so the parts' own timelines were joined instead: ", err)
	}
}
