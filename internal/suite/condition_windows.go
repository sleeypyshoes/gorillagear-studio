package suite

import (
	"syscall"
	"unsafe"
)

var powerStatus = syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemPowerStatus")

// HowWarm: Windows has no reading that every machine gives without being an administrator.
func HowWarm() *Heat { return nil }

func OwnPower() Power {
	var s struct {
		Line, Flag, Percent, Saver byte
		Left, Full                 uint32
	}
	if ok, _, _ := powerStatus.Call(uintptr(unsafe.Pointer(&s))); ok == 0 {
		return Power{}
	}
	return power(s.Line, s.Flag, s.Percent, s.Left)
}
