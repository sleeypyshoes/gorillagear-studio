package rescue

import (
	"bytes"
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func put(t *testing.T, dir, name string, b []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestVideoWithNoEndPlaysAgain(t *testing.T) {
	dir := t.TempDir()
	v := makeVideo(1, 300, 9000, 0, "", "")
	all := v.bytes()
	stopped := all[:len(v.head)+int(v.video)*3/4]
	broken := put(t, dir, "C0099.MP4", stopped)
	good := put(t, dir, "C0001.MP4", makeVideo(2, 200, 9000, 0, "", "").bytes())
	other := put(t, dir, "notes.txt", []byte("not a video"))
	if s, err := State(broken); s != Broken {
		t.Fatal(s, err)
	}
	if s, err := State(good); s != Fine {
		t.Fatal(s, err)
	}
	r, err := Repair(context.Background(), broken, []string{other, good}, func(int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	if r.Used != good || !r.Sound || r.Frames < 215 || math.Abs(r.Apart) > 0.25 || filepath.Base(r.File) != "C0099 repaired.MP4" {
		t.Fatalf("%+v", r)
	}
	if now, _ := os.ReadFile(broken); !bytes.Equal(now, stopped) {
		t.Error("the broken one was changed")
	}
	// every frame and sample is where it was
	f, n, _ := open(r.File)
	defer f.Close()
	got, err := opened(f, n)
	if err != nil {
		t.Fatal(err)
	}
	was, err := opened(bytes.NewReader(all), int64(len(all)))
	if err != nil {
		t.Fatal(err)
	}
	move := got.first - was.first
	for k, track := range got.film.tracks {
		for i, s := range track.samples {
			s.at -= move
			want := was.film.tracks[k].samples[i]
			if i == len(track.samples)-1 && s.run > 0 {
				want = want.some(0, s.many()) // the recording stopped in the middle of it
			}
			if s != want {
				t.Fatalf("track %d, %d: %+v was %+v", k, i, s, want)
			}
		}
	}
}

func TestVideoThatWasCopiedOnlyInPart(t *testing.T) {
	// one with its index first knows where everything is
	v := makeVideo(3, 200, 9000, 0, "", "")
	m, err := readMovie(v.tail[8:])
	if err != nil {
		t.Fatal(err)
	}
	shift := int64(len(m.index()))
	for _, k := range m.tracks {
		for i := range k.samples {
			k.samples[i].at += shift
		}
	}
	ftyp := len(v.head) - 16
	b := append(append(append([]byte{}, v.head[:ftyp]...), m.index()...), v.bytes()[ftyp:len(v.head)+int(v.video)/2]...)
	path := put(t, t.TempDir(), "web.mp4", b)
	if s, err := State(path); s != Broken {
		t.Fatal(s, err)
	}
	r, err := Repair(context.Background(), path, nil, func(int64, int64) {})
	if err != nil || r.Frames < 90 || r.Frames > 110 || !r.Sound || r.Used != "" {
		t.Fatalf("%+v %v", r, err)
	}
	if s, _ := State(r.File); s != Fine {
		t.Error("the new one is", s)
	}
}

func TestWhatCannotBeRepaired(t *testing.T) {
	dir := t.TempDir()
	v := makeVideo(4, 200, 9000, 0, "", "").bytes()
	broken := put(t, dir, "a.mp4", v[:len(v)/2])
	for name, b := range map[string][]byte{Empty: make([]byte, 100_000), Unknown: bytes.Repeat([]byte("words "), 20_000)} {
		if s, err := State(put(t, dir, name, b)); s != name {
			t.Errorf("%s was called %s (%v)", name, s, err)
		}
	}
	if _, err := Repair(context.Background(), broken, nil, func(int64, int64) {}); !errors.Is(err, ErrNeedsGood) {
		t.Error("with no good one:", err)
	}
	if _, err := Repair(context.Background(), broken, []string{broken}, func(int64, int64) {}); !errors.Is(err, ErrNeedsGood) {
		t.Error("with itself:", err)
	}
	if got, _ := filepath.Glob(filepath.Join(dir, "*repaired*")); len(got) != 0 {
		t.Error("left", got)
	}
}
