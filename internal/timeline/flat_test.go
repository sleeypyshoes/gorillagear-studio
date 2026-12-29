package timeline

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// recorded is a shoot folder with a timeline that PiPrompter wrote, and the files it uses.
func recorded(t *testing.T, from, to string, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	data, err := os.ReadFile(filepath.Join("testdata", from))
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "XML", to), string(data))
	for _, f := range files {
		write(t, filepath.Join(dir, filepath.FromSlash(f)), "x")
	}
	return dir
}

func filmed(t *testing.T) string {
	return recorded(t, "piprompter - Premiere.xml", "Bike - Premiere.xml", "Footage/Wide/C0001.MP4", "Footage/Close/C0001.MP4", "Audio/Intro - Sound 1 Original.wav", "Audio/Intro - Sound 2 Cleaned.wav")
}

func spoken(t *testing.T, which, name string) string {
	return recorded(t, "voiceover "+which+".xml", name+" - Audition.xml", "Audio/"+name+" - Sound 1 Original.wav", "Audio/"+name+" - Sound 2 Cleaned.wav")
}

func laid(tracks []FlatTrack) []string {
	out := []string{}
	for _, t := range tracks {
		for _, c := range t.Clips {
			out = append(out, fmt.Sprintf("%s %s: %.2f for %.2f from %.2f %v", t.Kind, t.Name, c.Start, c.Length, c.In, c.On))
		}
	}
	return out
}

// Nested timelines and multicam clips come apart into the clips themselves, where they play.
func TestFlatWithCameras(t *testing.T) {
	f, err := Flatten("Bike", []Part{{1, "Intro", []string{filmed(t)}}, {2, "Ride", nil}, {3, "End", []string{filmed(t)}}})
	if err != nil {
		t.Fatal(err)
	}
	if !f.Pictures() || f.FPS != 25 || f.Width != 3840 || f.Length != 40 {
		t.Errorf("%+v", f)
	}
	if f.Parts[1].Gap != "Not recorded yet" || f.Parts[1].Start != 15 || f.Parts[2].Start != 25 {
		t.Errorf("%+v", f.Parts)
	}
	// The cut is 12 to 17 s, then 20 to 30 s, of what was filmed. The wide began at 4 s and the close at 10 s
	want := []string{"video Close: 0.00 for 5.00 from 2.00 false", "video Close: 5.00 for 10.00 from 10.00 true",
		"video Wide: 0.00 for 5.00 from 8.00 true", "video Wide: 5.00 for 10.00 from 16.00 false",
		"audio 1 Original: 0.00 for 5.00 from 12.00 false", "audio 1 Original: 5.00 for 10.00 from 20.00 false",
		"audio 2 Cleaned: 0.00 for 5.00 from 12.00 true", "audio 2 Cleaned: 5.00 for 10.00 from 20.00 true",
		"video Wide: 25.00 for 5.00 from 8.00 true"} // the third part begins after the gap
	got := laid(f.Tracks)
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("no %q in\n%s", w, strings.Join(got, "\n"))
		}
	}
}

func TestFlatSoundOnly(t *testing.T) {
	a, b := spoken(t, "cleaned", "Facts"), spoken(t, "original", "End")
	f, err := Flatten("Facts", []Part{{1, "Facts & more", []string{a}}, {2, "End", []string{b}}, {3, "Left", []string{t.TempDir()}}})
	if err != nil {
		t.Fatal(err)
	}
	if f.Pictures() || f.Parts[2].Gap != "Recorded but not edited yet" {
		t.Errorf("%+v", f)
	}
	want := []string{"In use true 3", "1 Original false 3", "2 Cleaned false 3"}
	got := []string{}
	for _, m := range f.mix() {
		got = append(got, fmt.Sprint(m.name, " ", m.on, " ", len(m.clips)))
	}
	if !slices.Equal(got, want) { // the parts use different versions
		t.Errorf("got %q, want %q", got, want)
	}
	one, _ := Flatten("Facts", []Part{{1, "Facts", []string{a}}})
	if m := one.mix(); len(m) != 2 || m[0].on || !m[1].on || m[1].name != "2 Cleaned" {
		t.Errorf("one version for all needs no track of its own: %+v", m)
	}
	if _, err := Flatten("x", []Part{{1, "A", nil}}); !errors.Is(err, ErrNone) {
		t.Error(err)
	}

	session := f.Audition("Facts.sesx", filepath.Dir(a))
	d := xml.NewDecoder(bytes.NewReader(session))
	for {
		if _, err := d.Token(); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
	}
	// 44,100 samples a second: the second line begins at 3 s, 10 s into its file
	for _, w := range []string{`sampleRate="44100"`, `endPoint="308700"`, `sourceInPoint="441000" sourceOutPoint="617400" startPoint="132300"`,
		`<name>In use</name>`, "2. End", "Recorded but not edited yet: 3. Left", `relativePath="` + quoted(filepath.Join(filepath.Base(a), "Audio", "Facts - Sound 2 Cleaned.wav"))} {
		if !strings.Contains(string(session), w) {
			t.Errorf("no %s in the session", w)
		}
	}
	reaper := string(f.Reaper())
	for _, w := range []string{"POSITION 3.000000\n      LENGTH 4.000000", "SOFFS 10.000000", `MARKER 1 0.000000 "1. Facts & more" 0`, "MUTESOLO 1 0 0", `FILE "` + filepath.Join(a, "Audio", "Facts - Sound 2 Cleaned.wav")} {
		if !strings.Contains(reaper, w) {
			t.Errorf("no %s in the project", w)
		}
	}
	open := 0
	for _, line := range strings.Split(reaper, "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "<") {
			open++
		} else if line == ">" {
			open--
		}
	}
	if open != 0 {
		t.Error("something isn't closed")
	}
}
