package rescue

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func silent(int64, int64, int) {}

// a pair is what the A7 IV writes for one recording.
type pair struct {
	big, small         madeFile
	base               int64 // where its first piece went
	bigIndex           int64
	bigHead, smallHead int64
	end                int64
}

func up(at int64) int64 { return (at + madeBlock - 1) / madeBlock * madeBlock }

// record writes a clip and its small copy in turns, then the index and the start of each.
func record(c *fakeCard, at int64, seed uint64, frames int, when string) pair {
	p := pair{base: at}
	p.big = makeVideo(seed, frames, 2_000_000, clipPiece, when, "ILCE-7M4")
	p.small = makeVideo(seed+100, frames, 300_000, copyPiece, when, "ILCE-7M4")
	big, small := int64(0), int64(0)
	for big < p.big.video || small < p.small.video {
		// a small piece whenever there is as much of the small copy as of the clip
		if small < p.small.video && (big >= p.big.video || small*p.big.video < big*p.small.video) {
			p.small.onto(c, small, copyPiece, at)
			small, at = small+copyPiece, at+copyPiece
		} else {
			p.big.onto(c, big, clipPiece, at)
			big, at = big+clipPiece, at+clipPiece
		}
	}
	p.bigIndex = at
	c.put(at, p.big.tail)
	p.bigHead = up(at + int64(len(p.big.tail)))
	c.put(p.bigHead, p.big.head)
	at = p.bigHead + madeBlock
	c.put(at, p.small.tail)
	at = up(at + int64(len(p.small.tail)))
	p.smallHead = at
	c.put(at, p.small.head)
	p.end = at + madeBlock
	return p
}

func find(t *testing.T, c *fakeCard) Found {
	t.Helper()
	found, err := Look(context.Background(), c, c.size, silent)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestClipsWrittenInTurnsComeBackTheSame(t *testing.T) {
	c := exfat(3 << 30)
	one := record(c, madeHeap+8*madeBlock, 1, 110, "2026-12-26T09:10:11")
	two := record(c, one.end, 2, 70, "2026-12-27T18:00:00")
	found := find(t, c)
	if len(found.Clips) != 2 || found.Unknown != 0 || found.Bad != 0 {
		t.Fatalf("found %d clips, %d unknown, %d bad", len(found.Clips), found.Unknown, found.Bad)
	}
	for i, p := range []pair{one, two} {
		k := found.Clips[i]
		if !k.Whole || k.Copy == nil || k.Camera != "Sony A7 IV" || !k.Local || k.Wide != 1920 || k.High != 1080 {
			t.Fatalf("clip %d: %+v", i, k)
		}
		same(t, "the clip", k, k.size, p.big)
		same(t, "its small copy", k.Copy, k.Copy.size, p.small)
	}
	if got := found.Clips[0].Title(); got != "2026-12-26 09-10-11" {
		t.Error("named", got)
	}
	if found.Clips[0].Film() == nil {
		t.Error("it can't be shown before it is saved")
	}
}

func TestFilesThatAreStillThereAreLeftOut(t *testing.T) {
	c := exfat(1 << 30)
	p := record(c, madeHeap+8*madeBlock, 3, 70, "2026-12-26T09:10:11")
	kept := exfat(1<<30, there{"C0001.MP4", p.bigHead, p.big.size()}, there{"C0001S03.MP4", p.smallHead, p.small.size()})
	kept.pages = append(kept.pages, c.pages[4:]...)
	if found := find(t, kept); len(found.Clips) != 0 || found.Unknown != 0 {
		t.Errorf("found %+v", found)
	}
}

func TestCardThatSaysNothingOfItself(t *testing.T) {
	c := exfat(1 << 30)
	p := record(c, madeHeap+8*madeBlock, 4, 70, "2026-12-26T09:10:11")
	c.put(0, make([]byte, 24*sector))
	found := find(t, c)
	if len(found.Clips) != 1 || !found.Clips[0].Whole {
		t.Fatalf("found %+v", found)
	}
	same(t, "the clip", found.Clips[0], found.Clips[0].size, p.big)
}

func TestAllOfACardWithAListOfItsParts(t *testing.T) {
	c := exfat(1 << 30)
	p := record(c, madeHeap+8*madeBlock, 10, 70, "2026-12-26T09:10:11")
	const begins = 16 << 20
	whole := &fakeCard{size: c.size + begins}
	list := make([]byte, sector)
	list[446+4], list[446+8+1], list[510], list[511] = 7, 0x80, 0x55, 0xAA // 32,768 sectors in
	whole.put(0, list)
	for _, x := range c.pages {
		whole.put(x.at+begins, x.b)
	}
	found := find(t, whole)
	if len(found.Clips) != 1 {
		t.Fatalf("found %+v", found)
	}
	same(t, "the clip", found.Clips[0], found.Clips[0].size, p.big)
}

func TestStartOfAClipWrittenOver(t *testing.T) {
	c := exfat(2 << 30)
	p := record(c, madeHeap+8*madeBlock, 5, 110, "2026-12-26T09:10:11")
	c.put(p.base, []byte(strings.Repeat("something newer ", 90<<20/16)))
	found := find(t, c)
	if len(found.Clips) != 1 {
		t.Fatalf("found %+v", found)
	}
	k := found.Clips[0]
	if k.Whole || k.From <= 0 || k.From >= k.Seconds || k.Film() != nil {
		t.Fatalf("whole %v, from %v of %v", k.Whole, k.From, k.Seconds)
	}
	dir := t.TempDir()
	saved, err := k.Save(context.Background(), dir, func(int64) {})
	if err != nil || saved.Wrong != 0 || saved.Of == 0 || filepath.Dir(saved.File) != filepath.Join(dir, "Partly saved") {
		t.Fatalf("%+v %v", saved, err)
	}
	f, n, err := open(saved.File)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	x, err := opened(f, n)
	if err != nil {
		t.Fatal(err)
	}
	was, _ := readMovie(p.big.tail[8:be32(p.big.tail, 0)])
	seen := was.video().samples
	skip := slices.IndexFunc(seen, func(s sample) bool { return s.size == x.film.video().samples[0].size })
	if pic, sound := x.film.video().seconds(), x.film.tracks[1].seconds(); sound == 0 || math.Abs(pic-sound) > 0.21 || skip%10 != 0 || math.Abs(float64(skip)/madeRate-k.From) > 0.01 {
		t.Errorf("picture %v, sound %v, from frame %d, said %v", pic, sound, skip, k.From)
	}
	if s, err := State(saved.File); s != Fine {
		t.Error("what was saved is", s, err)
	}
}

// A clip that is all in one place, as most cameras write it.
func TestClipInOnePlace(t *testing.T) {
	c := exfat(256 << 20)
	v := makeVideo(6, 200, 40_000, 0, "2026-12-26T09:10:11", "ILCE-7M3")
	c.put(madeHeap+8*madeBlock, v.bytes())
	found := find(t, c)
	if len(found.Clips) != 1 || !found.Clips[0].Whole || found.Clips[0].Camera != "Sony A7 III" {
		t.Fatalf("found %+v", found)
	}
	dir := t.TempDir()
	for _, want := range []string{"2026-12-26 09-10-11.MP4", "2026-12-26 09-10-11 2.MP4"} {
		saved, err := found.Clips[0].Save(context.Background(), dir, func(int64) {})
		if err != nil || saved.Wrong != 0 || saved.Of != 200 || filepath.Base(saved.File) != want {
			t.Fatalf("%+v %v", saved, err)
		}
		f, n, err := open(saved.File)
		if err != nil {
			t.Fatal(err)
		}
		same(t, "the saved clip", f, n, v)
		f.Close()
	}
}

func TestPiecesOutOfOrderAreNotCalledAClip(t *testing.T) {
	c := exfat(1 << 30)
	p := record(c, madeHeap+8*madeBlock, 7, 110, "2026-12-26T09:10:11")
	c.put(p.base, make([]byte, p.bigIndex-p.base)) // nothing of the picture is left
	for _, m := range p.big.marks {
		c.put(p.base+m.at, make([]byte, 16))
	}
	if found := find(t, c); len(found.Clips) != 0 || found.Unknown != 2 {
		t.Errorf("found %d clips, %d unknown", len(found.Clips), found.Unknown)
	}
}

func TestStoppingAndCardsThatGiveNothing(t *testing.T) {
	c := exfat(1 << 30)
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, err := Look(ctx, c, c.size, silent); !errors.Is(err, context.Canceled) {
		t.Error("stopped, but said", err)
	}
	c.bad = func(int64) bool { return true }
	if _, err := Look(context.Background(), c, c.size, silent); !errors.Is(err, ErrUnreadable) {
		t.Error("nothing can be read, but said", err)
	}
	// some places are bad: the rest is still found
	c = exfat(1 << 30)
	p := record(c, madeHeap+64*madeBlock, 8, 70, "2026-12-26T09:10:11")
	c.bad = func(at int64) bool { return at > madeHeap+4*madeBlock && at < madeHeap+40*madeBlock }
	found := find(t, c)
	if len(found.Clips) != 1 || found.Bad == 0 {
		t.Fatalf("found %+v", found)
	}
	same(t, "the clip", found.Clips[0], found.Clips[0].size, p.big)
}

func TestNothingIsLeftOfASaveThatWasStopped(t *testing.T) {
	c := exfat(256 << 20)
	c.put(madeHeap+8*madeBlock, makeVideo(9, 200, 40_000, 0, "", "").bytes())
	k := find(t, c).Clips[0]
	ctx, stop := context.WithCancel(context.Background())
	stop()
	dir := t.TempDir()
	if _, err := k.Save(ctx, dir, func(int64) {}); !errors.Is(err, context.Canceled) {
		t.Error("said", err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Error("left", left)
	}
}

func TestCopyToAnotherDrive(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(from, "Small copies"), 0o755); err != nil {
		t.Fatal(err)
	}
	a, b := put(t, from, "a.MP4", []byte("one")), put(t, filepath.Join(from, "Small copies"), "a_Proxy.MP4", []byte("two"))
	put(t, to, "a.MP4", []byte("somebody else's"))
	told := int64(0)
	n, err := CopyTo(context.Background(), []string{a, b}, from, to, func(n int64) { told += n })
	if n != 2 || err != nil || told != 12 {
		t.Fatal(n, err, told)
	}
	for name, want := range map[string]string{"a.MP4": "somebody else's", "a 2.MP4": "one", "Small copies/a_Proxy.MP4": "two"} {
		if got, _ := os.ReadFile(filepath.Join(to, filepath.FromSlash(name))); string(got) != want {
			t.Errorf("%s is %q", name, got)
		}
	}
	if _, err := CopyTo(context.Background(), []string{filepath.Join(to, "a.MP4")}, from, to, func(int64) {}); err == nil {
		t.Error("a file from another folder was copied")
	}
}
