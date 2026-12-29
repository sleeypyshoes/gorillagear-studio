package rescue

import (
	"errors"
	"io"
	"os"
	"slices"
	"strings"
)

// Drive is a card, or anything else that can be unplugged, that is in this machine now.
type Drive struct {
	ID     string // what Open takes
	Name   string // the name it was given, if it can be read
	Place  string // where the person sees it: E:, or a folder. "" if it doesn't open
	Size   int64
	Opens  bool   // the computer can read its files
	Camera string // by what is on it now
}

var (
	// ErrNotAllowed is a machine that lets Studio read files, and not cards.
	ErrNotAllowed = errors.New("not allowed to read the card")
	// ErrNoDrive is a card that isn't there any more.
	ErrNoDrive = errors.New("no such card")
)

// Card is one that is open to be read. Nothing here can write to it.
type Card interface {
	io.ReaderAt
	io.Closer
}

// Drives lists the cards in this machine. False if there is no way to read one on this kind of machine.
func Drives() ([]Drive, bool) {
	list, can := drives()
	for i := range list {
		if list[i].Opens {
			list[i].Camera = cameraOn(list[i].Place)
		}
	}
	return list, can
}

// Open opens a card by its id from Drives, and by nothing else.
func Open(id string) (Card, int64, error) {
	list, _ := drives()
	i := slices.IndexFunc(list, func(d Drive) bool { return d.ID == id })
	if i < 0 {
		return nil, 0, ErrNoDrive
	}
	f, size, err := openDrive(list[i])
	if errors.Is(err, os.ErrPermission) {
		return nil, 0, ErrNotAllowed
	}
	return f, size, err
}

// OpenCopy opens a file that is a copy of a whole card.
func OpenCopy(path string) (Card, int64, error) { return openFile(path) }

func openFile(path string) (Card, int64, error) {
	f, size, err := open(path)
	if err != nil {
		return nil, 0, err
	}
	return f, size, nil
}

// cameraOn guesses which make of camera a card is from, by the folders it makes.
func cameraOn(place string) string {
	has := func(folder string) bool {
		st, err := os.Stat(strings.TrimRight(place, `\/`) + string(os.PathSeparator) + folder)
		return err == nil && st.IsDir()
	}
	switch {
	case has("M4ROOT") || has("PRIVATE"+string(os.PathSeparator)+"M4ROOT"):
		return "Sony"
	case dji(place):
		return "DJI"
	}
	return ""
}

func dji(place string) bool {
	in, err := os.ReadDir(strings.TrimRight(place, `\/`) + string(os.PathSeparator) + "DCIM")
	return err == nil && slices.ContainsFunc(in, func(e os.DirEntry) bool { return strings.HasPrefix(e.Name(), "DJI_") })
}
