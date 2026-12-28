package timeline

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func write(t *testing.T, path, text string) string {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// made is a timeline file the way PiPrompter writes one: a clip in a bin, everything in sync, and the cut.
func made(clip string, frames, base int, ntsc string) string {
	rate := fmt.Sprintf("<rate><timebase>%d</timebase><ntsc>%s</ntsc></rate>", base, ntsc)
	item := func(id int, inside string) string {
		return fmt.Sprintf(`<clipitem id="clipitem-%d"><masterclipid>masterclip-1</masterclipid><name>A &amp; B</name><start>0</start><end>%d</end>%s<link><linkclipref>clipitem-%d</linkclipref></link></clipitem>`, id, frames, inside, id)
	}
	seq := func(id int, name, inside string) string {
		return fmt.Sprintf(`<sequence id="sequence-%d"><name>%s</name><duration>%d</duration>%s<media><video><format><samplecharacteristics><width>3840</width><height>2160</height></samplecharacteristics></format><track MZ.TrackName="Wide">%s</track></video></media></sequence>`, id, name, frames, rate, inside)
	}
	return `<?xml version="1.0" encoding="UTF-8"?><!DOCTYPE xmeml><xmeml version="4"><project><name>x</name><children>` +
		`<bin><name>Footage</name><children><clip id="masterclip-1"><masterclipid>masterclip-1</masterclipid><name>c</name></clip></children></bin>` +
		seq(1, "Everything in sync", item(1, `<file id="file-1"><pathurl>`+clip+`</pathurl></file>`)) + seq(2, "Auto cut", item(2, `<sequence id="sequence-1"/>`)) +
		`</children></project></xmeml>`
}

func shoot(t *testing.T, frames, base int, ntsc string) string {
	dir := t.TempDir()
	clip := write(t, filepath.Join(dir, "Footage", "Wide", "C1 100%.MP4"), "x")
	write(t, filepath.Join(dir, "XML", "Take - Premiere.xml"), made(Address(clip), frames, base, ntsc))
	return dir
}

func sequences(t *testing.T, data []byte) []*node {
	t.Helper()
	top, err := parse(data)
	if err != nil {
		t.Fatal(err)
	}
	var found []*node
	top.walk(func(n *node) {
		if n.name == "sequence" && n.kid("media") != nil {
			found = append(found, n)
		}
	})
	return found
}

func TestPartsInOrderWithGaps(t *testing.T) {
	a, b, c := shoot(t, 250, 25, "FALSE"), shoot(t, 300, 30, "TRUE"), shoot(t, 50, 25, "FALSE")
	data, rep, err := Join("Bike & co", []Part{{1, "Intro", []string{a}}, {2, "First ride", nil}, {3, "The bike", []string{b, c}}, {4, "Verdict", []string{t.TempDir()}}}, true)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rep.Used, []string{a, b, c}) || !slices.Equal(rep.Gaps, []string{"First ride", "Verdict"}) || !slices.Equal(rep.Without, []string{"Verdict"}) || rep.Missing != 0 {
		t.Errorf("%+v", rep)
	}
	all := sequences(t, data)
	if len(all) != 7 {
		t.Fatalf("%d timelines", len(all))
	}
	video := all[6]
	if video.get("name") != "Bike & co" || video.get("duration") != "1050" { // 250, a gap of 250, 250 (10.01 s at 25), 50 and a gap of 250
		t.Error(video.get("name"), video.get("duration"))
	}
	got := []string{}
	for _, x := range video.kid("media").kid("video").kid("track").kids {
		got = append(got, x.get("name")+" "+x.get("start")+"-"+x.get("end")+" "+x.kid("sequence").id())
	}
	if want := []string{"1. Intro 0-250 r1-sequence-2", "3. The bike 500-750 r2-sequence-2", "3. The bike 750-800 r3-sequence-2"}; !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	marks := []string{}
	for _, m := range video.kids {
		if m.name == "marker" {
			marks = append(marks, m.get("name")+" "+m.get("in")+" "+m.get("out"))
		}
	}
	if want := []string{"1. Intro 0 -1", "Still to film: 2. First ride 250 500", "3. The bike 500 -1", "Recorded but not edited yet: 4. Verdict 800 1050"}; !slices.Equal(marks, want) {
		t.Errorf("got  %q\nwant %q", marks, want)
	}
	if w := video.kid("media").kid("video").kid("format").kid("samplecharacteristics").get("width"); w != "3840" {
		t.Error("the picture should be the size of the first part's, not", w)
	}
}

// Every name for a thing is used once, and everything that is named is there.
func TestNothingIsMixedUp(t *testing.T) {
	data, _, err := Join("x", []Part{{1, "A", []string{shoot(t, 250, 25, "FALSE")}}, {2, "B", []string{shoot(t, 250, 25, "FALSE")}}}, true)
	if err != nil {
		t.Fatal(err)
	}
	top, _ := parse(data)
	whole, named := map[string]int{}, map[string]bool{}
	top.walk(func(n *node) {
		if n.id() != "" && len(n.kids) > 0 {
			whole[n.id()]++
		} else if n.id() != "" {
			named[n.id()] = true
		}
		if n.name == "masterclipid" || n.name == "linkclipref" {
			named[n.text] = true
		}
	})
	for id, n := range whole {
		if n != 1 {
			t.Errorf("%s is there %d times", id, n)
		}
	}
	for id := range named {
		if whole[id] == 0 {
			t.Errorf("%s is used but isn't there", id)
		}
	}
	if s := string(data); !strings.Contains(s, "A &amp; B") || !strings.Contains(s, `MZ.TrackName="Wide"`) {
		t.Error("something in the timelines was changed")
	}
}

func TestAPartFilmedLater(t *testing.T) {
	data, _, err := Join("x", []Part{{3, "First ride", []string{shoot(t, 250, 25, "FALSE")}}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if all := sequences(t, data); len(all) != 2 || !strings.Contains(string(data), "<name>03 First ride</name>") {
		t.Error("it should hold that part's own timelines and no more")
	}
}

func TestWhichTimeline(t *testing.T) {
	dir := t.TempDir()
	one := `<xmeml version="4"><project><children><sequence id="s"><name>%s</name><duration>9</duration><rate><timebase>25</timebase></rate><media/></sequence></children></project></xmeml>`
	names := func() string {
		data, _, err := Join("x", []Part{{1, "A", []string{dir}}}, false)
		if err != nil {
			return err.Error()
		}
		return sequences(t, data)[0].get("name")
	}
	if got := names(); got != ErrNone.Error() {
		t.Error(got)
	}
	write(t, filepath.Join(dir, "XML", "a.xml"), "<xmeml><broken>")
	if got := names(); got != ErrNone.Error() {
		t.Error("a damaged one can't be used:", got)
	}
	for _, name := range []string{"Bike - Takes.xml", "Bike synced.xml", "Bike - Audition.xml", "Bike - Premiere.xml"} { // the better one wins
		write(t, filepath.Join(dir, "XML", name), fmt.Sprintf(one, name))
		if got := names(); got != name {
			t.Errorf("got %s, want %s", got, name)
		}
	}
}

func TestAnInterviewHasTheGuestInIt(t *testing.T) {
	dir := t.TempDir()
	guest := write(t, filepath.Join(dir, "Guest", "Guest 1.mp4"), "x")
	host := write(t, filepath.Join(dir, "Footage", "A7", "C1.MP4"), "x")
	uses := func() string {
		data, _, err := Join("x", []Part{{1, "A", []string{dir}}}, false)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	write(t, filepath.Join(dir, "XML", "Call - Premiere.xml"), made(Address(host), 100, 25, "FALSE"))
	if !strings.Contains(uses(), Address(host)) {
		t.Error("with nothing better, PiPrompter's edit is used")
	}
	write(t, filepath.Join(dir, "XML", "Call synced.xml"), made(Address(guest), 100, 25, "FALSE"))
	if !strings.Contains(uses(), Address(guest)) {
		t.Error("the guest was left out")
	}
	write(t, filepath.Join(dir, "XML", "Later - Premiere.xml"), made(Address(guest), 77, 25, "FALSE"))
	if !strings.Contains(uses(), "<duration>77</duration>") {
		t.Error("an edit with the guest in it is better than everything in sync")
	}
}

func TestFootageThatHasMoved(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "Footage", "Wide", "C1.MP4"), "x")
	close := write(t, filepath.Join(dir, "Footage", "Close up", "C1.MP4"), "x")
	voice := write(t, filepath.Join(dir, "Audio", "Facts, 100% - Sound 2 Cleaned.wav"), "x")
	find := finder(dir)
	for was, want := range map[string]string{
		"Facts, 100% - Sound 2 Cleaned.wav":                              Address(voice), // a voiceover's sound has only its name
		"Facts - Sound 3.wav":                                            "",
		"file://localhost/home/pi/Shoots/Bike/Footage/Close%20up/C1.MP4": Address(close),
		"file://localhost/D:/Shoots/Bike/Footage/Close%20up/C1.MP4":      Address(close),
		Address(close):                      Address(close),
		"file://localhost/elsewhere/C1.MP4": "", // it could be either
		"file://localhost/elsewhere/C2.MP4": "",
		"https://example.com/Wide/C1.MP4":   "",
	} {
		if got, ok := find(was); ok != (want != "") || ok && got != want {
			t.Errorf("%s: got %s %v", was, got, ok)
		}
	}
	if !strings.Contains(Address(close), "Close%20up") {
		t.Error(Address(close))
	}
}

func TestTheFolderAnySyncMakes(t *testing.T) {
	dir := t.TempDir() // with no shoot.json, it keeps its files in SYNCS
	write(t, filepath.Join(dir, "SYNCS", "XML", "Helmet.xml"), `<xmeml><project><children><sequence id="s"><duration>250</duration><rate><timebase>25</timebase></rate><media/></sequence></children></project></xmeml>`)
	if _, rep, err := Join("Bike", []Part{{1, "Ride", []string{dir}}}, true); err != nil || len(rep.Used) != 1 {
		t.Error(rep, err)
	}
}
