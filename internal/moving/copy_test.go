package moving

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func put(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func zipped(t *testing.T, text string) []byte {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	z.Write([]byte(text))
	z.Close()
	return b.Bytes()
}

func unzipped(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	z, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(path, err)
	}
	data, _ := io.ReadAll(z)
	return string(data)
}

func address(path string) string {
	parts := strings.Split(filepath.ToSlash(path), "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return "file://localhost/" + strings.TrimLeft(strings.Join(parts, "/"), "/")
}

// project makes a project's folder the way the apps leave one, and gives it back.
func project(t *testing.T) string {
	old := filepath.Join(t.TempDir(), "takes", "Projects", "The Last Shot")
	take := filepath.Join(old, "1 Warm evening", "2026-12-28 0311 Last Shot")
	clip, sound := filepath.Join(take, "cameras", "A7 IV C0001.mp4"), filepath.Join(take, "take 1.wav")
	footage := bytes.Repeat([]byte{0, 1, 2, 3}, 5000)
	put(t, clip, footage)
	put(t, sound, append([]byte("RIFF\x00\x00"), footage...))
	put(t, filepath.Join(old, "project.json"), []byte(`{"format":"project","version":1,"id":"p1","name":"The Last Shot"}`))
	put(t, filepath.Join(take, "shoot.json"), []byte(`{"name":"Last Shot","takes":["take 1.wav"]}`))
	put(t, filepath.Join(take, "timeline.xml"), []byte(`<?xml version="1.0"?><xmeml><file id="a"><pathurl>`+address(clip)+`</pathurl></file>`+
		`<file id="b"><pathurl>`+address(sound)+`</pathurl></file><file id="c"><pathurl>`+address(filepath.Join(take, "gone.mp4"))+`</pathurl></file>`+
		`<file id="d"><pathurl>file://localhost/somewhere/else/music.wav</pathurl></file></xmeml>`))
	put(t, filepath.Join(take, "Premiere", "Last Shot.prproj"), zipped(t, `<?xml version="1.0"?><PremiereData><Media><FilePath>`+clip+`</FilePath>`+
		`<ActualMediaFilePath>`+clip+`</ActualMediaFilePath><RelativePath>..\cameras\A7 IV C0001.mp4</RelativePath></Media></PremiereData>`))
	put(t, filepath.Join(take, "report.csv"), append([]byte{0xef, 0xbb, 0xbf}, []byte("clip,offset\r\n\""+clip+"\",1.5\r\n")...))
	put(t, filepath.Join(old, "Edit", "edit.json"), []byte(`{"xml":`+quote(filepath.Join(take, "timeline.xml"))+`}`))
	units := utf16.Encode([]rune("clip=" + clip + "\r\n"))
	wide := []byte{0xff, 0xfe}
	for _, u := range units {
		wide = append(wide, byte(u), byte(u>>8))
	}
	put(t, filepath.Join(take, "notes.txt"), wide)
	os.Chtimes(clip, time.Unix(1700000000, 0), time.Unix(1700000000, 0))
	return old
}

func quote(s string) string { return `"` + strings.ReplaceAll(s, `\`, `\\`) + `"` }

func TestACopyThatPointsAtItself(t *testing.T) {
	old := project(t)
	before := map[string][]byte{}
	filepath.Walk(old, func(path string, info os.FileInfo, err error) error {
		if !info.IsDir() {
			before[path], _ = os.ReadFile(path)
		}
		return nil
	})
	place := filepath.Join(t.TempDir(), "Videos", "GORILLAGEAR Studio")
	os.MkdirAll(place, 0o755)
	to := filepath.Join(place, "The Last Shot")
	var told int64
	r, err := Copy(context.Background(), old, to, to, func(done int64) { told = done })
	if err != nil {
		t.Fatal(err)
	}
	if !r.Good() || r.Files != 9 || len(r.Changed) != 5 || r.Places != 8 || r.Links != 7 || told != r.Bytes {
		t.Errorf("%+v", r)
	}
	// One clip was missing before, and still is: that is said, and doesn't stop the move
	if len(r.Already) != 1 || r.Already[0] != (Link{"1 Warm evening/2026-12-28 0311 Last Shot/timeline.xml", "1 Warm evening/2026-12-28 0311 Last Shot/gone.mp4"}) {
		t.Errorf("%+v", r.Already)
	}
	take := filepath.Join(to, "1 Warm evening", "2026-12-28 0311 Last Shot")
	clip := filepath.Join(take, "cameras", "A7 IV C0001.mp4")
	xml, _ := os.ReadFile(filepath.Join(take, "timeline.xml"))
	if !strings.Contains(string(xml), "<pathurl>"+address(clip)+"</pathurl>") || !strings.Contains(string(xml), "file://localhost/somewhere/else/music.wav") || strings.Contains(string(xml), "takes") {
		t.Errorf("%s", xml)
	}
	if p := unzipped(t, filepath.Join(take, "Premiere", "Last Shot.prproj")); !strings.Contains(p, "<FilePath>"+clip+"</FilePath><ActualMediaFilePath>"+clip+"</ActualMediaFilePath><RelativePath>..\\cameras\\A7 IV C0001.mp4</RelativePath>") {
		t.Errorf("%s", p)
	}
	if csv, _ := os.ReadFile(filepath.Join(take, "report.csv")); !bytes.HasPrefix(csv, []byte{0xef, 0xbb, 0xbf}) || !strings.Contains(string(csv), `"`+clip+`",1.5`) {
		t.Errorf("%q", csv)
	}
	if edit, _ := os.ReadFile(filepath.Join(to, "Edit", "edit.json")); string(edit) != `{"xml":`+quote(filepath.Join(take, "timeline.xml"))+`}` {
		t.Errorf("%s", edit)
	}
	notes, _ := os.ReadFile(filepath.Join(take, "notes.txt"))
	units := make([]uint16, len(notes)/2-1)
	for i := range units {
		units[i] = uint16(notes[2+2*i]) | uint16(notes[3+2*i])<<8
	}
	if notes[0] != 0xff || notes[1] != 0xfe || string(utf16.Decode(units)) != "clip="+clip+"\r\n" {
		t.Errorf("%q", notes)
	}
	// The footage is the same, byte for byte and with its date; and nothing in the old folder was touched
	got, _ := os.ReadFile(clip)
	info, _ := os.Stat(clip)
	if !bytes.Equal(got, bytes.Repeat([]byte{0, 1, 2, 3}, 5000)) || info.ModTime().Unix() != 1700000000 {
		t.Error("the footage changed on the way", info.ModTime())
	}
	for path, was := range before {
		if now, _ := os.ReadFile(path); !bytes.Equal(now, was) {
			t.Error("the old folder was changed:", path)
		}
	}
}

func TestWhatStopsAMove(t *testing.T) {
	old := project(t)
	take := filepath.Join(old, "1 Warm evening", "2026-12-28 0311 Last Shot")
	units := utf16.Encode([]rune(filepath.Join(take, "cameras", "A7 IV C0001.mp4")))
	var wide []byte
	for _, u := range units {
		wide = append(wide, byte(u), byte(u>>8))
	}
	put(t, filepath.Join(old, "Whole.prproj"), zipped(t, `<PremiereData><ImporterPrefs Encoding="base64">`+base64.StdEncoding.EncodeToString(wide)+`</ImporterPrefs></PremiereData>`))
	to := filepath.Join(t.TempDir(), "The Last Shot")
	r, err := Copy(context.Background(), old, to, to, nil)
	if err != nil || r.Good() || len(r.Packed) != 1 || r.Packed[0] != "Whole.prproj" {
		t.Errorf("%+v %v", r, err)
	}
	// Never over something that is there, never into itself, and it stops when it is told to
	if _, err := Copy(context.Background(), old, to, to, nil); err == nil {
		t.Error("it copied over a folder that was there")
	}
	if _, err := Copy(context.Background(), old, filepath.Join(old, "Edit", "copy"), filepath.Join(old, "Edit", "copy"), nil); err == nil {
		t.Error("it copied a folder into itself")
	}
	stopped, stop := context.WithCancel(context.Background())
	stop()
	if _, err := Copy(stopped, old, to+" 2", to+" 2", nil); err == nil {
		t.Error("it went on after it was stopped")
	}
}

func TestACopyKnownByAnotherName(t *testing.T) {
	// The copy is made beside where it will be, and given its name once it has passed: its files already say the name
	old := project(t)
	place := t.TempDir()
	final, making := filepath.Join(place, "The Last Shot"), filepath.Join(place, "The Last Shot.moving")
	r, err := Copy(context.Background(), old, making, final, nil)
	if err != nil || !r.Good() || r.Links != 7 {
		t.Fatalf("%+v %v", r, err)
	}
	if err := os.Rename(making, final); err != nil {
		t.Fatal(err)
	}
	xml, _ := os.ReadFile(filepath.Join(final, "1 Warm evening", "2026-12-28 0311 Last Shot", "timeline.xml"))
	if !strings.Contains(string(xml), address(filepath.Join(final, "1 Warm evening", "2026-12-28 0311 Last Shot", "take 1.wav"))) || strings.Contains(string(xml), ".moving") {
		t.Errorf("%s", xml)
	}
}
