package rescue

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const atOnce = 8 << 20

// ReadAt reads the clip as the file it was.
func (c *Clip) ReadAt(b []byte, at int64) (int, error) {
	done := 0
	for done < len(b) && at < c.size {
		i := slices.IndexFunc(c.parts, func(p extent) bool { return at >= p.file && at < p.file+p.size })
		if i < 0 {
			return done, io.ErrUnexpectedEOF // written over
		}
		p := c.parts[i]
		n, err := c.card.ReadAt(b[done:min(int64(len(b)), int64(done)+p.file+p.size-at)], p.card+at-p.file)
		done, at = done+n, at+int64(n)
		if err != nil && !errors.Is(err, io.EOF) || n == 0 {
			return done, cmpErr(err)
		}
	}
	if done < len(b) {
		return done, io.EOF
	}
	return done, nil
}

func cmpErr(err error) error {
	if err == nil {
		return io.ErrUnexpectedEOF
	}
	return err
}

// Film is the clip as something a browser can play before it is saved: the small copy, if there is one. Nil if some is lost.
func (c *Clip) Film() io.ReadSeeker {
	if c.Copy != nil {
		c = c.Copy
	}
	if !c.Whole {
		return nil
	}
	return io.NewSectionReader(c, 0, c.size)
}

// Title is a clip's name by when it was filmed.
func (c *Clip) Title() string {
	if c.Started.IsZero() {
		return "No date"
	}
	t := c.Started
	if !c.Local {
		t = t.Local()
	}
	return t.Format("2006-01-02 15-04-05")
}

// Saved is a clip that was written to a folder.
type Saved struct {
	File  string
	Copy  string // its small copy, or ""
	Wrong int    // frames that are damaged
	Of    int
}

// Save writes a clip, and its small copy in a folder of its own, and then checks every frame of what it wrote.
func (c *Clip) Save(ctx context.Context, folder string, wrote func(int64)) (Saved, error) {
	name := c.Title()
	if !c.Whole {
		folder = filepath.Join(folder, "Partly saved")
	}
	var out Saved
	file, err := c.into(ctx, folder, name, ".MP4", wrote)
	if err != nil {
		return out, err
	}
	out.File = file
	if out.Wrong, out.Of, err = Check(ctx, file); err != nil {
		return out, err
	}
	if c.Copy != nil {
		// by the name the clip got, so that they stay a pair
		base := strings.TrimSuffix(filepath.Base(file), ".MP4")
		if out.Copy, err = c.Copy.into(ctx, filepath.Join(folder, "Small copies"), base, "_Proxy.MP4", wrote); err != nil {
			return out, err
		}
		wrong, _, err := Check(ctx, out.Copy)
		if err != nil {
			return out, err
		}
		if wrong > 0 {
			os.Remove(out.Copy) // the clip itself is what matters, and an editor makes another
			out.Copy = ""
		}
	}
	return out, nil
}

func (c *Clip) into(ctx context.Context, folder, name, ending string, wrote func(int64)) (string, error) {
	if c.Whole {
		return write(folder, name, ending, func(f io.Writer) error { return pass(ctx, f, c, 0, c.size, wrote) })
	}
	return write(folder, name, ending, func(f io.Writer) error {
		return remake(ctx, f, c, c.first, c.film, c.lost, c.last, wrote)
	})
}

// write makes a file under a name that nothing has yet. One that isn't finished has another ending, and doesn't stay.
func write(folder, name, ending string, fill func(io.Writer) error) (string, error) {
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(folder, name+ending)
	for n := 2; ; n++ {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			break
		}
		path = filepath.Join(folder, name+" "+strconv.Itoa(n)+ending)
	}
	part := path + ".part"
	f, err := os.Create(part)
	if err != nil {
		return "", err
	}
	err = fill(f)
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err == nil {
		err = os.Rename(part, path)
	}
	if err != nil {
		os.Remove(part)
		return "", err
	}
	return path, nil
}

func pass(ctx context.Context, w io.Writer, r io.ReaderAt, from, to int64, wrote func(int64)) error {
	b := make([]byte, atOnce)
	for at := from; at < to; {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := r.ReadAt(b[:min(int64(len(b)), to-at)], at)
		if n == 0 && err != nil {
			return fmt.Errorf("reading: %w", cmpErr(err))
		}
		if _, err := w.Write(b[:n]); err != nil {
			return err
		}
		at += int64(n)
		wrote(int64(n))
	}
	return nil
}

// remake writes a file afresh: what came before the video, some of the video, and a new index for it.
func remake(ctx context.Context, w io.Writer, r io.ReaderAt, first int64, m *movie, from, to int64, wrote func(int64)) error {
	var head bytes.Buffer
	for at := int64(0); at < first; {
		b, ok := boxAt(r, at, first)
		if !ok || b.kind == "mdat" {
			break
		}
		if b.end() > first {
			break
		}
		if b.kind != "moov" && b.kind != "free" {
			if _, err := io.Copy(&head, io.NewSectionReader(r, b.at, b.size)); err != nil {
				return err
			}
		}
		at = b.end()
	}
	size := make([]byte, 16)
	binary.BigEndian.PutUint32(size, 1)
	copy(size[4:], "mdat")
	binary.BigEndian.PutUint64(size[8:], uint64(to-from+16))
	head.Write(size)
	move := int64(head.Len()) - from
	n := &movie{raw: m.raw, wide: m.wide, high: m.high}
	for _, t := range m.tracks {
		k := *t
		k.samples = slices.Clone(t.samples)
		for i := range k.samples {
			k.samples[i].at += move
		}
		n.tracks = append(n.tracks, &k)
	}
	if _, err := w.Write(head.Bytes()); err != nil {
		return err
	}
	if err := pass(ctx, w, r, from, to, wrote); err != nil {
		return err
	}
	_, err := w.Write(n.index())
	return err
}

// Check goes through every frame of a video and counts those that don't add up. It can't tell damage inside a frame's picture.
func Check(ctx context.Context, path string) (wrong, of int, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0, 0, err
	}
	x, err := opened(f, st.Size())
	if err != nil {
		return 0, 0, err
	}
	v := x.film.video()
	for i, s := range v.samples {
		if i%1000 == 0 && ctx.Err() != nil {
			return wrong, len(v.samples), ctx.Err()
		}
		if s.at+s.size > st.Size() || known(v.codec) && !adds(f, s.at, s.size) {
			wrong++
		}
	}
	return wrong, len(v.samples), nil
}

// file is a video file, as far as it can be read.
type file struct {
	film  *movie
	first int64 // where the video itself begins
	last  int64 // and where the file says it ends
	head  bool  // it begins as a video does
}

func opened(r io.ReaderAt, size int64) (file, error) {
	var x file
	var bad error = errNoIndex
	for at := int64(0); ; {
		b, ok := boxAt(r, at, size)
		if !ok {
			break
		}
		switch b.kind {
		case "ftyp":
			x.head = true
		case "mdat":
			if x.first == 0 {
				x.first, x.last = b.body(), b.end()
			}
		case "moov":
			if b.end() > size || b.size > mostIndex {
				bad = errIndex
				break
			}
			raw := make([]byte, b.size-b.head)
			if _, err := r.ReadAt(raw, b.body()); err != nil && !errors.Is(err, io.EOF) {
				return x, err
			}
			if x.film, bad = readMovie(raw); bad != nil {
				x.film = nil
			}
		}
		at = b.end()
	}
	return x, bad
}
