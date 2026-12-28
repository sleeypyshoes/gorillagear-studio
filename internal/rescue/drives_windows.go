package rescue

import (
	"os"
	"strings"
	"syscall"
	"unsafe"
)

var (
	kernel    = syscall.NewLazyDLL("kernel32.dll")
	letters   = kernel.NewProc("GetLogicalDrives")
	driveType = kernel.NewProc("GetDriveTypeW")
	volumeOf  = kernel.NewProc("GetVolumeInformationW")
	control   = kernel.NewProc("DeviceIoControl")
)

const (
	takenOut  = 2       // GetDriveType: it can be
	fixed     = 3       // a fast card reader says this of its card too
	howLong   = 0x7405C // IOCTL_DISK_GET_LENGTH_INFO
	notReady  = 21      // a reader with no card in it
	smallCard = 64 << 20
)

// drives are the letters that can be unplugged, and of the others those in the format cameras use or that can't be read. A disk
// inside the computer is NTFS, so it isn't among them.
func drives() ([]Drive, bool) {
	var out []Drive
	system := strings.ToUpper(os.Getenv("SystemDrive"))
	have, _, _ := letters.Call()
	for i := range 26 {
		letter := string(rune('A'+i)) + ":"
		if have&(1<<i) == 0 || letter == system || i < 2 {
			continue
		}
		root, _ := syscall.UTF16PtrFromString(letter + `\`)
		kind, _, _ := driveType.Call(uintptr(unsafe.Pointer(root)))
		if kind != takenOut && kind != fixed {
			continue
		}
		var name, format [261]uint16
		ok, _, err := volumeOf.Call(uintptr(unsafe.Pointer(root)), uintptr(unsafe.Pointer(&name[0])), 261, 0, 0, 0, uintptr(unsafe.Pointer(&format[0])), 261)
		if ok == 0 && err == syscall.Errno(notReady) {
			continue
		}
		f := syscall.UTF16ToString(format[:])
		if kind == fixed && ok != 0 && f != "exFAT" && f != "FAT32" {
			continue
		}
		d := Drive{ID: letter, Name: syscall.UTF16ToString(name[:]), Opens: ok != 0}
		if d.Opens {
			d.Place = letter + `\`
		}
		if c, size, err := openDrive(d); err == nil {
			d.Size = size
			c.Close()
		}
		if d.Size > 0 && d.Size < smallCard {
			continue
		}
		out = append(out, d)
	}
	return out, true
}

// openDrive reads the card itself and not its files. Windows lets anyone do that with a card, and only an administrator with a
// disk inside the computer.
func openDrive(d Drive) (Card, int64, error) {
	f, err := os.Open(`\\.\` + d.ID)
	if err != nil {
		return nil, 0, err
	}
	var size int64
	var n uint32
	ok, _, err := control.Call(f.Fd(), howLong, 0, 0, uintptr(unsafe.Pointer(&size)), 8, uintptr(unsafe.Pointer(&n)), 0)
	if ok == 0 || size <= 0 {
		f.Close()
		return nil, 0, err
	}
	return f, size, nil
}
