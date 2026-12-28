package desktop

import (
	"syscall"
	"unsafe"
)

var (
	user32                   = syscall.NewLazyDLL("user32.dll")
	enumWindows              = user32.NewProc("EnumWindows")
	isWindowVisible          = user32.NewProc("IsWindowVisible")
	isIconic                 = user32.NewProc("IsIconic")
	getWindowText            = user32.NewProc("GetWindowTextW")
	getClassName             = user32.NewProc("GetClassNameW")
	showWindow               = user32.NewProc("ShowWindow")
	setForegroundWindow      = user32.NewProc("SetForegroundWindow")
	allowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
	sendInput                = user32.NewProc("SendInput")
)

const swRestore = 9

// What EnumWindows calls. Windows never gives back the room for one, so there is only this one.
var eachWindow = syscall.NewCallback(func(w, list uintptr) uintptr {
	found := *(**[]uintptr)(unsafe.Pointer(&list))
	*found = append(*found, w)
	return 1
})

func words(of *syscall.LazyProc, window uintptr) string {
	var text [512]uint16
	n, _, _ := of.Call(window, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)))
	return syscall.UTF16ToString(text[:n])
}

// pageWindows are the windows that show the page, those of its own first.
func pageWindows(title string, browsers bool) (out []uintptr) {
	var all, others []uintptr
	enumWindows.Call(eachWindow, uintptr(unsafe.Pointer(&all)))
	for _, w := range all {
		if seen, _, _ := isWindowVisible.Call(w); seen == 0 { // a minimised one counts as visible
			continue
		}
		if class := words(getClassName, w); class != "Chrome_WidgetWin_1" && class != "MozillaWindowClass" {
			continue
		}
		switch text := words(getWindowText, w); {
		case isPage(text, title, false):
			out = append(out, w)
		case isPage(text, title, browsers):
			others = append(others, w)
		}
	}
	return append(out, others...)
}

func raise(title string, browsers bool) bool {
	found := pageWindows(title, browsers)
	if len(found) == 0 {
		return false
	}
	if small, _, _ := isIconic.Call(found[0]); small != 0 {
		showWindow.Call(found[0], swRestore)
	}
	letFront()
	ok, _, _ := setForegroundWindow.Call(found[0])
	return ok != 0
}

// letFront: Windows lets only the program that was used last put a window in front. A mouse that moves by nothing makes that
// this one, and it lets whatever it starts do the same.
func letFront() {
	var nothing [40]byte // an INPUT, of the kind mouse, with nothing in it. 40 bytes on a 64-bit Windows, the only kind there is a hub for
	sendInput.Call(1, uintptr(unsafe.Pointer(&nothing[0])), unsafe.Sizeof(nothing))
	allowSetForegroundWindow.Call(^uintptr(0)) // any program
}
