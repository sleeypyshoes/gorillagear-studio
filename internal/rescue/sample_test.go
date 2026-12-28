package rescue

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// TestWriteSamples writes what the hub's tests use, internal/hub/testdata: a small card with lost clips, a good video and one
// that stopped. SAMPLES=<that folder> go test -run TestWriteSamples ./internal/rescue
func TestWriteSamples(t *testing.T) {
	dir := os.Getenv("SAMPLES")
	if dir == "" {
		t.Skip("only when they are to be made again")
	}
	c := exfat(96 << 20)
	at := int64(madeHeap + 8*madeBlock)
	for i, when := range []string{"2026-12-26T09:10:11", "2026-12-26T09:24:40", "2026-12-26T10:02:05", "2026-12-26T11:47:30", "2026-12-26T14:05:00", "2026-12-27T18:00:00", "2026-12-27T18:20:09"} {
		about := int64(50_000)
		if i == 6 {
			about = 1_200_000 // long enough to have a start and an end
		}
		v := makeVideo(uint64(i+20), 30, about, madeBlock, when, "ILCE-7M4")
		c.put(at, v.head)
		v.onto(c, 0, v.video, at+int64(len(v.head)))
		end := at + int64(len(v.head)) + v.video
		c.put(end, v.tail)
		if i == 6 { // something newer is over the first frames of the last one
			c.put(at+64<<10, make([]byte, 5<<20))
		}
		at = up(end + int64(len(v.tail)))
	}
	write := func(name string, from io.Reader) {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		z, _ := gzip.NewWriterLevel(f, gzip.BestCompression)
		if _, err := io.Copy(z, from); err != nil {
			t.Fatal(err)
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
	}
	var card bytes.Buffer
	b := make([]byte, 1<<20)
	for at := int64(0); at < c.size; at += int64(len(b)) {
		if _, err := c.ReadAt(b, at); err != nil {
			t.Fatal(err)
		}
		card.Write(b)
	}
	write("card.img.gz", &card)
	good, stopped := makeVideo(40, 100, 9000, 0, "", ""), makeVideo(41, 100, 9000, 0, "", "")
	write("good.mp4.gz", bytes.NewReader(good.bytes()))
	write("stopped.mp4.gz", bytes.NewReader(stopped.bytes()[:stopped.size()*3/4]))
	found := find(t, c)
	for _, k := range found.Clips {
		t.Log(k.Title(), k.Whole, k.From, k.Seconds, k.Bytes)
	}
}
