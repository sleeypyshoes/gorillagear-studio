package library

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// tone is a WAV of silence.
func tone(seconds float64, rate int) []byte {
	n := int(seconds*float64(rate)) * 2
	b := &bytes.Buffer{}
	b.WriteString("RIFF")
	_ = binary.Write(b, binary.LittleEndian, uint32(36+n))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(rate * 2), uint16(2), uint16(16)} {
		_ = binary.Write(b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	_ = binary.Write(b, binary.LittleEndian, uint32(n))
	b.Write(make([]byte, n))
	return b.Bytes()
}

func put(t *testing.T, path string, data []byte) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func open(t *testing.T) *Library { return &Library{Dir: filepath.Join(t.TempDir(), "studio")} }

// all looks until there is nothing more to come.
func all(t *testing.T, l *Library) ([]Sound, []Folder) {
	t.Helper()
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	l.Again()
	for {
		list, folders, looking := l.Own(ctx)
		if !looking {
			return list, folders
		}
		if ctx.Err() != nil {
			t.Fatal("it never stopped looking")
		}
	}
}

func titles(list []Sound) string {
	var got []string
	for _, s := range list {
		got = append(got, s.Title)
	}
	return strings.Join(got, ", ")
}

func TestEveryStockSoundIsWhatItsListSays(t *testing.T) {
	if len(Stock()) < 100 {
		t.Fatalf("%d in the stock", len(Stock()))
	}
	l, seen, files := open(t), map[string]bool{}, map[string]bool{listName: true}
	for _, s := range Stock() {
		if seen[s.ID] || s.ID == "stock-" {
			t.Errorf("%s: the id %q is used twice", s.Title, s.ID)
		}
		seen[s.ID], files[strings.TrimPrefix(s.file, "stock/")] = true, true
		if s.Kind != Effect || s.Group == "" || s.About == "" || s.Source == "" || !strings.HasPrefix(s.Link, "https://") || !s.Free || s.Own {
			t.Errorf("something is missing: %+v", s)
		}
		f, name, _, err := l.Open(s)
		if err != nil {
			t.Error(s.Title, err)
			continue
		}
		data, _ := io.ReadAll(f)
		f.Close()
		seconds, rate, err := measureFrom(bytes.NewReader(data), int64(len(data)), name)
		if err != nil || math.Abs(seconds-s.Seconds) > 0.03 || rate != s.Rate {
			t.Errorf("%s: it is %.3f s at %d, and the list says %.3f at %d. %v", s.Title, seconds, rate, s.Seconds, s.Rate, err)
		}
	}
	there, _ := stockFiles.ReadDir("stock")
	for _, f := range there {
		if !files[f.Name()] {
			t.Error(f.Name(), "isn't on the list, so nothing says what it may be used for")
		}
	}
}

func TestBrokenFilesAreNoSounds(t *testing.T) {
	good := tone(1, 48000)
	for name := range kinds {
		for _, data := range [][]byte{nil, []byte("hello"), bytes.Repeat([]byte{0xff}, 5000), bytes.Repeat([]byte{0}, 5000), good[:30]} {
			if s, _, err := measureFrom(bytes.NewReader(data), int64(len(data)), "x"+name); err == nil {
				t.Errorf("%s: %d bytes were taken for %f seconds", name, len(data), s)
			}
		}
	}
	if s, rate, err := measureFrom(bytes.NewReader(good[:len(good)/2]), int64(len(good)/2), "x.wav"); err != nil || rate != 48000 || math.Abs(s-0.5) > 0.01 {
		t.Error("one that was cut off is as long as what is left:", s, rate, err)
	}
}

func TestOwnFolders(t *testing.T) {
	l, mine := open(t), t.TempDir()
	creak := put(t, filepath.Join(mine, "Doors", "old_door-creak.wav"), tone(1.5, 48000))
	put(t, filepath.Join(mine, "Beds", "Slow evening.wav"), tone(40, 8000))
	put(t, filepath.Join(mine, "Music", "Sting.wav"), tone(3, 8000))
	put(t, filepath.Join(mine, "notes.txt"), []byte("no"))
	put(t, filepath.Join(mine, "broken.mp3"), []byte("no"))
	put(t, filepath.Join(mine, ".hidden", "x.wav"), tone(1, 8000))
	if err := l.AddFolder(mine, ""); err != nil {
		t.Fatal(err)
	}
	if err := l.AddFolder(mine+string(filepath.Separator), "Bought from Boom Library"); err != nil {
		t.Fatal(err)
	}
	list, folders := all(t, l)
	if len(list) != 3 || len(folders) != 2 || folders[1].Licence != "Bought from Boom Library" {
		t.Fatal(titles(list), folders)
	}
	by := map[string]Sound{}
	for _, s := range list {
		by[s.Title] = s
	}
	door := by["old door creak"]
	if door.Kind != Effect || door.Group != "Doors" || door.Seconds != 1.5 || door.Rate != 48000 || !door.Own || door.Free || door.Licence != "Bought from Boom Library" {
		t.Errorf("%+v", door)
	}
	if by["Slow evening"].Kind != Music || by["Sting"].Kind != Music {
		t.Error("music is what is long, or in a folder that says so")
	}
	// A file that came, one that went, and one that changed.
	put(t, filepath.Join(mine, "Rain.wav"), tone(2, 8000))
	put(t, creak, tone(2.5, 48000))
	if err := os.Remove(filepath.Join(mine, "Music", "Sting.wav")); err != nil {
		t.Fatal(err)
	}
	list, _ = all(t, l)
	if got := titles(list); len(list) != 3 || !strings.Contains(got, "Rain") || strings.Contains(got, "Sting") {
		t.Error(got)
	}
	if s, ok := l.Get(context.Background(), door.ID); !ok || s.Seconds != 2.5 {
		t.Error("it has the same id, and its new length:", s)
	}
	// A drive that is taken out.
	if err := os.Rename(mine, mine+"-away"); err != nil {
		t.Fatal(err)
	}
	if list, folders = all(t, l); len(list) != 0 || !folders[1].Gone {
		t.Error(titles(list), folders)
	}
	if err := os.Rename(mine+"-away", mine); err != nil {
		t.Fatal(err)
	}
	if err := l.DropFolder(mine); err != nil {
		t.Fatal(err)
	}
	if list, folders = all(t, l); len(list) != 0 || len(folders) != 1 {
		t.Error(titles(list), folders)
	}
	if _, err := os.Stat(creak); err != nil {
		t.Error("nothing in the folder is touched")
	}
}

func TestFoldersThatAreTooMuch(t *testing.T) {
	l := open(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.MkdirAll(l.Given(), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{home, filepath.Dir(home), filepath.VolumeName(home) + string(filepath.Separator), l.Dir, l.Given(), filepath.Join(home, "nothing")} {
		if err := l.AddFolder(f, ""); err == nil {
			t.Error(f, "was taken")
		}
	}
}

func TestAPacksListSaysWhatItIs(t *testing.T) {
	l, mine := open(t), t.TempDir()
	put(t, filepath.Join(mine, "Pack", "Music", "a.wav"), tone(2, 8000))
	put(t, filepath.Join(mine, "Pack", "Music", "b.wav"), tone(2, 8000))
	data, _ := json.Marshal([]Entry{{File: `Music\a.wav`, Title: "City Sunshine", Kind: Music, Licence: "CC0 1.0", Maker: "Kevin MacLeod", Link: "javascript:x"}, {File: "../../other.wav", Title: "No"}})
	put(t, filepath.Join(mine, "Pack", listName), data)
	put(t, filepath.Join(mine, listName), []byte(`{"some":"other program"}`))
	if err := l.AddFolder(mine, ""); err != nil {
		t.Fatal(err)
	}
	list, _ := all(t, l)
	if len(list) != 2 {
		t.Fatal(titles(list))
	}
	if s := list[0]; s.Title != "City Sunshine" || !s.Free || s.Maker != "Kevin MacLeod" || s.Link != "" || !s.Own || s.Seconds != 2 || s.Group != "Music" {
		t.Errorf("%+v", s)
	}
	if s := list[1]; s.Title != "b" || s.Licence != NotNoted || s.Free {
		t.Errorf("%+v", s)
	}
}

func TestOneThatIsHandedOver(t *testing.T) {
	l := open(t)
	a, err := l.Add(`C:\sounds\My: whoosh.wav`, "I made it", bytes.NewReader(tone(1, 48000)))
	if err != nil || a.Title != "My- whoosh" || a.Licence != "I made it" || a.Seconds != 1 || a.Kind != Effect {
		t.Fatalf("%+v %v", a, err)
	}
	if again, err := l.Add("My- whoosh.wav", "", bytes.NewReader(tone(1, 48000))); err != nil || again.ID != a.ID {
		t.Error("the same one is kept once:", again, err)
	}
	other, err := l.Add("My- whoosh.wav", "", bytes.NewReader(tone(2, 48000)))
	if err != nil || other.ID == a.ID || other.Title != "My- whoosh 2" || other.Licence != NotNoted {
		t.Error("another one with that name has a name of its own:", other, err)
	}
	for _, name := range []string{"x.exe", "x.wav", "../../x.txt", ""} {
		if _, err := l.Add(name, "", strings.NewReader("no sound")); err == nil {
			t.Error(name, "was taken")
		}
	}
	list, folders := all(t, l)
	if len(list) != 2 || !strings.Contains(titles(list), "My- whoosh 2") || folders[0].Count != 2 {
		t.Error(titles(list), list, folders)
	}
	if err := l.Note(l.Given(), "From a friend"); err != nil {
		t.Fatal(err)
	}
	for _, s := range func() []Sound { list, _ := all(t, l); return list }() {
		if want := map[bool]string{true: "I made it", false: "From a friend"}[s.ID == a.ID]; s.Licence != want {
			t.Error(s.Title, s.Licence, "not", want)
		}
	}
	if s, ok := l.Get(context.Background(), other.ID); !ok || s.Seconds != 2 {
		t.Error(s, ok)
	}
}

func TestIntoAProject(t *testing.T) {
	l, mine, project := open(t), t.TempDir(), t.TempDir()
	from := put(t, filepath.Join(mine, "creak.wav"), tone(1, 48000))
	if err := l.AddFolder(mine, "Mine"); err != nil {
		t.Fatal(err)
	}
	list, _ := all(t, l)
	ctx := context.Background()
	s, first, err := l.Into(ctx, list[0].ID, project)
	if err != nil || first != filepath.Join(project, "Sounds", "creak.wav") || s.Seconds != 1 || s.Rate != 48000 {
		t.Fatal(s, first, err)
	}
	if _, again, err := l.Into(ctx, list[0].ID, project); err != nil || again != first {
		t.Error("the copy that is there is used again:", again, err)
	}
	put(t, from, tone(2, 48000))
	all(t, l)
	if _, changed, err := l.Into(ctx, list[0].ID, project); err != nil || changed == first {
		t.Error("a changed one never goes over the one an edit uses:", changed, err)
	}
	st := Stock()[0]
	_, file, err := l.Into(ctx, st.ID, project)
	if err != nil || filepath.Base(file) != st.Title+".mp3" {
		t.Error(file, err)
	}
	used, _ := os.ReadFile(filepath.Join(project, "Sounds", usedName))
	if n := strings.Count(string(used), "creak.wav: Mine"); n != 1 || !strings.Contains(string(used), st.Title+".mp3: "+st.Licence) || !strings.Contains(string(used), "creak 2.wav: Mine") {
		t.Errorf("%s", used)
	}
	if _, _, err := l.Into(ctx, "own-nothing", project); err == nil {
		t.Error("there is no such sound")
	}
	if err := os.Remove(from); err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.Into(ctx, list[0].ID, project); err == nil {
		t.Error("it has gone")
	}
	if left, _ := filepath.Glob(filepath.Join(project, "Sounds", ".tmp-*")); len(left) != 0 {
		t.Error(left)
	}
}

func TestFind(t *testing.T) {
	list := []Sound{
		{Title: "Soft tap", Group: "Taps", About: "A quiet button", Seconds: 0.2, Kind: Effect},
		{Title: "Old wooden door creak", Group: "Doors", Seconds: 2, Kind: Effect},
		{Title: "Door close", Group: "Doors", Seconds: 1, Kind: Effect},
		{Title: "Cloth swish", Group: "Whooshes", Seconds: 1, Kind: Effect},
		{Title: "Evening", Group: "Music", About: "Calm piano", Seconds: 90, Kind: Music},
	}
	for ask, want := range map[string]string{
		"creaking door":           "Old wooden door creak, Door close",
		"Whooshes":                "Cloth swish",
		"swoosh sound effect":     "Cloth swish",
		"gentle music":            "Evening",
		"button":                  "Soft tap",
		"helicopter":              "",
		"the old door of a house": "Old wooden door creak, Door close",
	} {
		if got := titles(Find(list, Ask{Words: ask})); got != want {
			t.Errorf("%q found %q, not %q", ask, got, want)
		}
	}
	if got := titles(Find(list, Ask{Kind: Music})); got != "Evening" {
		t.Error(got)
	}
	if got := titles(Find(list, Ask{Longest: 1})); got != "Soft tap, Door close, Cloth swish" {
		t.Error(got)
	}
	if g := Groups(list); len(g) != 4 || g[1].Count != 2 {
		t.Error(g)
	}
}
