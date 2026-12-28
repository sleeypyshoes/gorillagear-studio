package desktop

import (
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func readProp(w uintptr, id uint32) string {
	coInitialize.Call(0, 2)
	var p *properties
	r, _, _ := propertiesOf.Call(w, uintptr(unsafe.Pointer(&propertyStore)), uintptr(unsafe.Pointer(&p)))
	if int32(r) < 0 || p == nil {
		return fmt.Sprintf("ERR %x", r)
	}
	defer syscall.SyscallN(p.does.release, uintptr(unsafe.Pointer(p)))
	key := propertyKey{appUserModel, id}
	var v propertyText
	syscall.SyscallN(p.does.getValue, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&v)))
	if v.kind != 31 || v.text == nil {
		return fmt.Sprintf("kind %d", v.kind)
	}
	s := unsafe.Slice(v.text, 400)
	return syscall.UTF16ToString(s)
}

func shot(t *testing.T, name string) {
	f := filepath.Join(t.TempDir(), "s.png")
	ps := `Add-Type -AssemblyName System.Windows.Forms,System.Drawing; $b=[System.Windows.Forms.Screen]::PrimaryScreen.Bounds; $h=60; $i=New-Object System.Drawing.Bitmap $b.Width,$h; $g=[System.Drawing.Graphics]::FromImage($i); $g.CopyFromScreen(0,$b.Height-$h,0,0,$i.Size); $i.Save('` + f + `')`
	out, err := exec.Command("powershell", "-NoProfile", "-Command", ps).CombinedOutput()
	b, _ := os.ReadFile(f)
	fmt.Printf("SHOT %s %v %s %s\n", name, err, strings.TrimSpace(string(out)), base64.StdEncoding.EncodeToString(b))
}

func state(name, profile string) uintptr {
	ws := ownWindows(profile)
	fmt.Println("STATE", name, "windows", ws)
	for _, w := range ws {
		var big, small uintptr
		sendMessage.Call(w, getIcon, 1, 0, 2, 2000, uintptr(unsafe.Pointer(&big)))
		sendMessage.Call(w, getIcon, 0, 0, 2, 2000, uintptr(unsafe.Pointer(&small)))
		fmt.Printf("  %q id=%q cmd=%q icon=%q name=%q big=%x small=%x\n", words(getWindowText, w), readProp(w, 5), readProp(w, 2), readProp(w, 3), readProp(w, 4), big, small)
	}
	if len(ws) > 0 {
		return ws[0]
	}
	return 0
}

func TestTryIcon(t *testing.T) {
	if os.Getenv("STUDIO_WINDOWS") == "" {
		t.Skip()
	}
	svg, _ := os.ReadFile("../hub/web/icon.svg")
	ico, _ := filepath.Abs("../../packaging/studio.ico")
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/icon.svg" {
			w.Header().Set("Content-Type", "image/svg+xml")
			w.Write(svg)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<!doctype html><title>GORILLAGEAR Studio</title><link rel=icon href=icon.svg><script>setInterval(()=>fetch('/ping').then(r=>r.text()).then(t=>{if(t=='go')location.href='/two'}).catch(()=>location.reload()),3000)</script>Here`))
	})
	l, _ := net.Listen("tcp", "127.0.0.1:18070")
	s := &http.Server{Handler: h}
	go s.Serve(l)
	p := &Pages{Dir: t.TempDir()}
	a := "http://127.0.0.1:18070/"
	prof := p.profile(a)
	if err := p.Open(a, "", nil); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		time.Sleep(500 * time.Millisecond)
		if i%4 == 0 {
			state(fmt.Sprint("start ", i), prof)
		}
	}
	shot(t, "1-as-today")
	w := state("today", prof)
	look := Look{ID: "GorillaGear.Studio", Name: "GORILLAGEAR Studio", Program: ico, Args: "--installed"}
	fmt.Println("SAY", look.say(w))
	time.Sleep(3 * time.Second)
	state("said", prof)
	shot(t, "2-said")
	s.Close() // the hub goes away, as in an update
	time.Sleep(8 * time.Second)
	state("hub gone", prof)
	shot(t, "3-hub-gone")
	l, _ = net.Listen("tcp", "127.0.0.1:18070")
	s = &http.Server{Handler: h}
	go s.Serve(l)
	time.Sleep(10 * time.Second)
	state("hub back", prof)
	shot(t, "4-hub-back")
	p.open[prof].close()
	time.Sleep(2 * time.Second)
}
