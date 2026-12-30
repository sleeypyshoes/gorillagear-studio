package hub

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/edits"
	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

const withPictures = `<xmeml version="4"><project><name>x</name><children><sequence id="s"><name>x - Auto cut</name><duration>250</duration><rate><timebase>25</timebase></rate>
<media><video><format><samplecharacteristics><width>1920</width><height>1080</height></samplecharacteristics></format><track><clipitem id="c"><name>a.mp4</name><start>0</start><end>250</end><in>0</in><out>250</out>
<file id="f"><name>a.mp4</name><pathurl>file://localhost/a.mp4</pathurl><rate><timebase>25</timebase></rate><duration>250</duration><media><video/></media></file></clipitem></track></video></media></sequence></children></project></xmeml>`

// wholeAsk is what AnySync is given.
type wholeAsk struct {
	Project syncProject `json:"project"`
	Flat    struct {
		Tracks []any `json:"tracks"`
	} `json:"flat"`
	Dir string `json:"dir"`
}

// filmedWhole is a project whose Intro and The bird are both edited, with pictures, and an AnySync of that version.
func filmedWhole(t *testing.T, version string) (*Hub, *editor, string) {
	h, _, e, id := partlyEdited(t, `{"state":"done"}`)
	for _, rec := range []string{"intro", "bird"} {
		write(t, filepath.Join(e.folder, rec, "XML", "x synced.xml"), withPictures)
		write(t, filepath.Join(e.folder, rec, "shoot.json"), `{"format":"shoot","version":1,"id":"`+rec+`","started":{"ts":1},"devices":[{"id":"a","kind":"camera","name":"Wide"}]}`)
	}
	write(t, filepath.Join(h.Dir, "apps", "anysync.json"), `{"id":"anysync","name":"AnySync","kind":"app","version":"`+version+`","launch":["`+os.Args[0]+`"]}`)
	h.forgetApps()
	suite.SetPremiere(h.Dir, 2027)
	return h, e, id
}

func madeOf(t *testing.T, h *Hub, id string) projects.Shown {
	t.Helper()
	p, _, err := h.projectNow(id)
	if err != nil || p.Edit == nil {
		t.Fatal("no edit was made:", err)
	}
	return p
}

func TestAnySyncMakesTheWholeEdit(t *testing.T) {
	h, _, id := filmedWhole(t, wholeSince)
	var got wholeAsk
	var args []string
	h.last = func(_ string, a ...string) (string, error) {
		args = a
		data, err := os.ReadFile(a[slices.Index(a, "--project")+1])
		if err != nil {
			t.Error(err)
		}
		json.Unmarshal(data, &got)
		project, plain := filepath.Join(got.Dir, "Birds.prproj"), filepath.Join(got.Dir, "Birds - whole project.xml")
		write(t, project, "a project")
		write(t, plain, "<xmeml/>")
		said, _ := json.Marshal(object{"result": "check", "notes": []string{"Something to know."}, "files": []string{project, plain}, "premiere": project})
		return string(said), nil
	}
	said := does(t, h, "/api/projects/"+id+"/edit", `{}`, 200)
	contains(t, "the edit", said, `"making":[]`, `"notes":["Something to know."]`, `{"part":"The end","why":"Not recorded yet."}`)
	if !strings.HasSuffix(strings.Join(args, " "), "--premiere-year 2027") {
		t.Error("asked with:", args)
	}
	parts := got.Project.Parts
	if len(parts) != 3 || len(parts[0].Recordings) != 1 || !parts[0].Recordings[0].Pictures || len(parts[2].Recordings) != 0 || len(got.Flat.Tracks) == 0 {
		t.Errorf("AnySync was given %+v", got)
	}
	p := madeOf(t, h, id)
	if p.Edit.Premiere != "Birds.prproj" || p.Edit.File != "Birds - whole project.xml" || p.Edit.Added || len(p.Edit.Recordings) != 2 {
		t.Errorf("noted: %+v", p.Edit)
	}
	if left, _ := filepath.Glob(filepath.Join(p.Edit.Folder, "Birds.xml")); left != nil {
		t.Error("the parts' own timelines, joined, aren't wanted as well")
	}
	file := premiereMade(p)
	if file == "" || !h.opensMade(p, &bringing{}, false) {
		t.Error("that project is the one to open")
	}

	if !asWritten(p, file) {
		t.Error("it is as it was made, so its parts get their subtitles")
	}
	write(t, strings.TrimSuffix(file, ".prproj")+".prlock", "")
	if asWritten(p, file) {
		t.Error("it is open, so it may have been worked in")
	}
	os.Remove(strings.TrimSuffix(file, ".prproj") + ".prlock")
	saved := time.UnixMilli(p.Edit.At).Add(time.Minute)
	os.Chtimes(file, saved, saved)
	if asWritten(p, file) {
		t.Error("it was saved since, so it is the person's")
	}

	// The person works in one of an earlier edit: it stays theirs, until they ask for the newer
	old := filepath.Join(t.TempDir(), "Mine.prproj")
	write(t, old, "work")
	e, ok := h.edits.Of(id)
	if !ok {
		var err error
		if e, err = h.edits.Start(edits.Edit{Project: id, Name: "Birds", App: edits.Premiere, File: old}); err != nil {
			t.Fatal(err)
		}
	}
	h.edits.Change(e.ID, func(e *edits.Edit) error {
		e.File, e.Brought = old, &edits.Brought{File: "Birds.xml", Made: p.Edit.At - 1}
		_, err := e.Add(edits.Long, "Birds", "t1", 10)
		return err
	})
	if h.opensMade(p, &bringing{}, false) || !h.opensMade(p, &bringing{bringAsk: bringAsk{again: true}}, false) {
		t.Error("their own work first, and the newer one when it is asked for")
	}
}

// Without AnySync's help there is still an edit.
func TestTheWholeEditWithoutAnySync(t *testing.T) {
	for what, c := range map[string]struct {
		version string
		last    func(string, ...string) (string, error)
	}{
		"too old":      {"0.28.1", func(string, ...string) (string, error) { t.Error("an old one was asked"); return "", nil }},
		"stopped":      {wholeSince, func(string, ...string) (string, error) { return `{"result":"stopped","notes":["No."]}`, nil }},
		"said nothing": {wholeSince, func(string, ...string) (string, error) { return "", errors.New("it crashed") }},
		"no such file": {wholeSince, func(string, ...string) (string, error) { return `{"result":"ready","files":["/gone.xml"]}`, nil }},
	} {
		t.Run(what, func(t *testing.T) {
			h, _, id := filmedWhole(t, c.version)
			h.last = c.last
			does(t, h, "/api/projects/"+id+"/edit", `{}`, 200)
			p := madeOf(t, h, id)
			if p.Edit.File != "Birds.xml" || p.Edit.Premiere != "" || !isThere(filepath.Join(p.Edit.Folder, p.Edit.File)) || premiereMade(p) != "" {
				t.Errorf("%+v", p.Edit)
			}
		})
	}
}

// Every part of a whole project gets its own subtitles, though its sound is two timelines down, and what it is cut from gets none.
func TestEveryPartGetsSubtitles(t *testing.T) {
	all := []premiere.Timeline{{ID: "top", Name: "Birds", Length: 20}}
	clips := map[string][]premiere.Clip{}
	for i, name := range []string{"1. Intro", "2. The bird"} {
		sync := premiere.Timeline{ID: "sync" + name, Name: name + " - Everything in sync", Length: 60}
		multi := premiere.Timeline{ID: "multi" + name, Name: name + " - Multicam", Length: 60}
		all = append(all, premiere.Timeline{ID: name, Name: name, Length: 10}, sync, multi)
		at := float64(i * 10)
		clips["top"] = append(clips["top"], premiere.Clip{Source: name, Start: at, End: at + 10, Video: true}, premiere.Clip{Source: name, Start: at, End: at + 10})
		clips[name] = []premiere.Clip{{Source: multi.Name, Start: 0, End: 10, In: 5, Video: true}, {Source: sync.Name, Start: 0, End: 10, In: 5}}
		clips[sync.ID] = []premiere.Clip{{Name: name + ".wav", Media: "/" + name + ".wav", Start: 0, End: 60}}
		clips[multi.ID] = []premiere.Clip{{Name: name + ".mp4", Media: "/" + name + ".mp4", Start: 0, End: 60, Video: true}}
	}
	got, err := captionsFor(withWords(all), all, func(id string) ([]premiere.Clip, error) { return clips[id], nil }, func(file string) []shoots.Line {
		return []shoots.Line{{Start: 6, End: 8, Text: "Words of " + file}}
	})
	if err != nil || len(got) != 3 {
		t.Fatal(got, err)
	}
	for _, c := range got {
		if c.timeline.ID == "top" {
			if len(c.lines) != 0 || !c.inside {
				t.Error("the whole one shows those of its parts:", c)
			}
		} else if len(c.lines) != 1 || c.lines[0].Start != 1 {
			t.Error(c.timeline.Name, "has", c.lines)
		}
	}
}
