package rescue

import (
	"errors"
	"os"
	"testing"
)

// The disk Windows itself is on is never offered. It is read here the same way as a card, as test machines have no card.
func TestReadingADriveItself(t *testing.T) {
	letter := os.Getenv("SystemDrive")
	list, can := Drives()
	if !can {
		t.Fatal("cards can't be read")
	}
	for _, d := range list {
		t.Logf("%+v", d)
		if d.ID == letter {
			t.Error("the disk Windows is on was offered")
		}
	}
	if _, _, err := Open(letter); !errors.Is(err, ErrNoDrive) {
		t.Error("the disk Windows is on:", err)
	}
	f, size, err := openDrive(Drive{ID: letter})
	if errors.Is(err, os.ErrPermission) {
		t.Skip("only an administrator can read this one")
	}
	if err != nil || size < 1<<30 {
		t.Fatal(size, err)
	}
	defer f.Close()
	b := make([]byte, 16)
	if _, err := (lined{f, size}).ReadAt(b, 0); err != nil || string(b[3:7]) != "NTFS" {
		t.Errorf("%q %v", b, err)
	}
	if _, err := (lined{f, size}).ReadAt(b, size/2+5); err != nil {
		t.Error("in the middle:", err)
	}
}
