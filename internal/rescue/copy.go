package rescue

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ErrCopy is a copy that isn't the same as what it was made from.
var ErrCopy = errors.New("the copy isn't the same")

// CopyTo copies files that are somewhere in one folder to another, in the same folders, and reads each back to see that it is
// the same. tell hears of every byte twice: once written, and once read back.
func CopyTo(ctx context.Context, files []string, from, to string, tell func(int64)) (int, error) {
	for n, file := range files {
		rel, err := filepath.Rel(from, file)
		if err != nil || !filepath.IsLocal(rel) {
			return n, os.ErrInvalid
		}
		f, size, err := open(file)
		if err != nil {
			return n, err
		}
		was, ending := sha256.New(), filepath.Ext(rel)
		made, err := write(filepath.Join(to, filepath.Dir(rel)), strings.TrimSuffix(filepath.Base(rel), ending), ending, func(w io.Writer) error {
			return pass(ctx, io.MultiWriter(w, was), f, 0, size, tell)
		})
		f.Close()
		if err != nil {
			return n, err
		}
		now := sha256.New()
		if f, size, err = open(made); err == nil {
			err = pass(ctx, now, f, 0, size, tell)
			f.Close()
		}
		if err == nil && !bytes.Equal(was.Sum(nil), now.Sum(nil)) {
			err = ErrCopy
		}
		if err != nil {
			os.Remove(made)
			return n, err
		}
	}
	return len(files), nil
}
