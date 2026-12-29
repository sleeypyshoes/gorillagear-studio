package hub

import (
	"bytes"
	"compress/gzip"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// A recording's own edit can be done while its project has none, and while the
// Premiere project it opens has nothing in it. An AI took "done" for both.
func TestDoneSaysWhichEditIsDone(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	folder := t.TempDir()
	suite.ChangeShootFolders(h.Dir, folder, "")
	key := connectAI(t, h, connect.Look)
	id := made(t, h, "/api/projects", `{"name":"Studio facts"}`)
	shoot := filepath.Join(folder, "Take 1")
	write(t, filepath.Join(shoot, "shoot.json"), `{"format":"shoot","version":1,"id":"rec1","name":"Take 1","started":{"ts":1}}`)
	pack := func(inside string) {
		var b bytes.Buffer
		w := gzip.NewWriter(&b)
		w.Write([]byte(`<?xml version="1.0"?><PremiereData Version="3">` + inside + `</PremiereData>`))
		w.Close()
		write(t, filepath.Join(shoot, "Premiere", "Take 1.prproj"), b.String())
	}
	pretendApp(t, h, "piprompter", map[string]string{
		"/recordings": `{"recordings":[{"stamp":"s9","name":"Take 1","project":"theirs"},{"stamp":"s8","name":"Loose"}]}`,
		"/scripts":    `{"projects":[{"id":"theirs","name":"Studio facts","studio":"` + id + `"}],"scripts":[]}`,
		"/jobs": `{"jobs":[{"stamp":"s9","facts":{"shoot":` + strconv.Quote(shoot) + `},"stages":{"conform":{"state":"done"}}},
			{"stamp":"s8","facts":{},"stages":{"conform":{"state":"done"}}}]}`})

	// Studio has seen the recording before it has an edit
	if said, _ := use(t, h, key, "list_sessions", `{}`); strings.Contains(said, "editor_file") {
		t.Error("no edit yet:", said)
	}
	pack(`<Project ObjectRef="1"/>`)
	said, ok := use(t, h, key, "list_sessions", `{}`)
	contains(t, "an empty project", said, `"own edit":"done"`, `"project_edit":"not made yet"`, `"empty":true`, "Take 1.prproj")
	if !ok || strings.Count(said, "project_edit") != 1 || strings.Count(said, "editor_file") != 1 {
		t.Error("one with neither says so:", said)
	}
	pack(`<Project ObjectRef="1"/><Sequence ObjectUID="a"/>`)
	said, _ = use(t, h, key, "list_sessions", `{}`)
	contains(t, "with its timelines in it", said, `"empty":false`)
}
