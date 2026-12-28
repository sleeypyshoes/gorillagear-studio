package desktop

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var (
	findWindowEx     = user32.NewProc("FindWindowExW")
	getWindowProcess = user32.NewProc("GetWindowThreadProcessId")
	propertiesOf     = syscall.NewLazyDLL("shell32.dll").NewProc("SHGetPropertyStoreForWindow")
	coInitialize     = syscall.NewLazyDLL("ole32.dll").NewProc("CoInitializeEx")
	coUninitialize   = syscall.NewLazyDLL("ole32.dll").NewProc("CoUninitialize")
	appUserModel     = syscall.GUID{Data1: 0x9F4C2855, Data2: 0x9F79, Data3: 0x4B39, Data4: [8]byte{0xA8, 0xD0, 0xE1, 0xD4, 0x2D, 0xE1, 0xD5, 0xF3}}
	propertyStore    = syscall.GUID{Data1: 0x886D8EEB, Data2: 0x8CF2, Data3: 0x4446, Data4: [8]byte{0x8D, 0x02, 0xCD, 0xBA, 0x1D, 0xBD, 0xCF, 0x99}}
)

const (
	relaunchCommand = 2
	relaunchIcon    = 3
	relaunchName    = 4
	appID           = 5
)

type propertyKey struct {
	of syscall.GUID
	id uint32
}

type propertyText struct { // a PROPVARIANT that holds text
	kind uint16
	_    [3]uint16
	text *uint16
	_    uintptr
}

// properties is Windows' IPropertyStore.
type properties struct {
	does *struct {
		queryInterface, addRef, release, getCount, getAt, getValue, setValue, commit uintptr
	}
}

// ownWindows are the windows of the browser that keeps its things in this folder. It has a hidden window with the folder's name, so they are found also after the hub was started again.
func ownWindows(profile string) (out []uintptr) {
	class, _ := syscall.UTF16PtrFromString("Chrome_MessageWindow")
	name, err := syscall.UTF16PtrFromString(profile)
	if err != nil {
		return nil
	}
	onlyMessages := ^uintptr(2) // HWND_MESSAGE, -3
	hidden, _, _ := findWindowEx.Call(onlyMessages, 0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(name)))
	if hidden == 0 {
		return nil
	}
	owner := processOf(hidden)
	var all []uintptr
	enumWindows.Call(eachWindow, uintptr(unsafe.Pointer(&all)))
	for _, w := range all {
		if seen, _, _ := isWindowVisible.Call(w); seen != 0 && processOf(w) == owner && words(getClassName, w) == "Chrome_WidgetWin_1" {
			out = append(out, w)
		}
	}
	return out
}

func processOf(window uintptr) (id uint32) {
	getWindowProcess.Call(window, uintptr(unsafe.Pointer(&id)))
	return id
}

// dress gives this page's windows their look, also one that is still opening. A browser that is open already for the page may
// take some time over another window.
func (l Look) dress(profile string) {
	done := map[uintptr]bool{}
	for range 100 {
		for _, w := range ownWindows(profile) {
			done[w] = done[w] || l.say(w)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// say gives the taskbar the window's name, icon and what opens it again.
func (l Look) say(window uintptr) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, _ := coInitialize.Call(0, 2); int32(r) >= 0 {
		defer coUninitialize.Call()
	}
	var p *properties
	if r, _, _ := propertiesOf.Call(window, uintptr(unsafe.Pointer(&propertyStore)), uintptr(unsafe.Pointer(&p))); int32(r) < 0 || p == nil {
		return false
	}
	defer syscall.SyscallN(p.does.release, uintptr(unsafe.Pointer(p)))
	for _, one := range []struct {
		id   uint32
		text string
	}{{relaunchCommand, `"` + l.Program + `" ` + l.Args}, {relaunchName, l.Name}, {relaunchIcon, l.Program + ",0"}, {appID, l.ID}} { // Windows wants the ID last
		text, err := syscall.UTF16PtrFromString(one.text)
		if err != nil {
			return false
		}
		key, value := propertyKey{appUserModel, one.id}, propertyText{kind: 31, text: text} // VT_LPWSTR
		if r, _, _ := syscall.SyscallN(p.does.setValue, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&value))); int32(r) < 0 {
			return false
		}
	}
	r, _, _ := syscall.SyscallN(p.does.commit, uintptr(unsafe.Pointer(p)))
	return int32(r) >= 0
}
