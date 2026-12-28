package desktop

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// told is one of the things that the taskbar was told about a window.
func told(window uintptr, id uint32) string {
	coInitialize.Call(0, 2)
	defer coUninitialize.Call()
	var p *properties
	propertiesOf.Call(window, uintptr(unsafe.Pointer(&propertyStore)), uintptr(unsafe.Pointer(&p)))
	if p == nil {
		return ""
	}
	defer syscall.SyscallN(p.does.release, uintptr(unsafe.Pointer(p)))
	key, value := propertyKey{appUserModel, id}, propertyText{}
	syscall.SyscallN(p.does.getValue, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&value)))
	if value.kind != 31 {
		return ""
	}
	return syscall.UTF16ToString(unsafe.Slice(value.text, 300))
}

func TestTheTaskbarShowsStudioAndNotTheBrowser(t *testing.T) {
	if os.Getenv("STUDIO_WINDOWS") == "" {
		t.Skip("opens windows: set STUDIO_WINDOWS to do it")
	}
	page := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<!doctype html><title>Studio</title><script>setTimeout(() => location.reload(), 2000)</script>Here"))
	})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: page}
	go server.Serve(l)
	address := "http://" + l.Addr().String() + "/"
	icon, _ := filepath.Abs("../../packaging/studio.ico")
	look := Look{ID: "GORILLAGEAR.Studio", Name: "GORILLAGEAR Studio", Program: icon, Args: "--installed"}
	p := &Pages{Dir: t.TempDir()}
	if err := p.Open(address, "", nil); err != nil {
		t.Fatal(err)
	}
	defer func() {
		p.open[p.profile(address)].close()
		time.Sleep(2 * time.Second) // it lets go of its folder
	}()
	is := func(when, want string) {
		t.Helper()
		var got string
		for range 100 {
			if w := ownWindows(p.profile(address)); len(w) == 1 {
				if got = told(w[0], appID); got == want || want == "" && got != "" {
					return
				}
			}
			time.Sleep(200 * time.Millisecond)
		}
		t.Fatalf("%s: %q", when, got)
	}
	is("the browser's own", "")
	shot(t, "control")
	(&Pages{Dir: p.Dir, Look: look}).Dress(address) // as after an update, with the window from before still open
	is("dressed", look.ID)
	time.Sleep(3 * time.Second)
	is("once the page has loaded again", look.ID)
	server.Close()
	time.Sleep(5 * time.Second)
	is("with Studio closed", look.ID)
	shot(t, "dressed-gone")
	w := ownWindows(p.profile(address))[0]
	if name, opens := told(w, relaunchName), told(w, relaunchCommand); name != look.Name || opens != `"`+icon+`" --installed` {
		t.Error("pinned, it would be", name, opens)
	}
}
