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
	"testing"
	"time"
)

func shot(t *testing.T, name string) {
	f := filepath.Join(t.TempDir(), "s.png")
	ps := `Add-Type -AssemblyName System.Windows.Forms,System.Drawing; $b=[System.Windows.Forms.Screen]::PrimaryScreen.Bounds; $h=60; $i=New-Object System.Drawing.Bitmap $b.Width,$h; $g=[System.Drawing.Graphics]::FromImage($i); $g.CopyFromScreen(0,$b.Height-$h,0,0,$i.Size); $i.Save('` + f + `')`
	out, err := exec.Command("powershell", "-NoProfile", "-Command", ps).CombinedOutput()
	b, _ := os.ReadFile(f)
	fmt.Printf("SHOT %s %v %s %s\n", name, err, strings.TrimSpace(string(out)), base64.StdEncoding.EncodeToString(b))
}

func TestTryIcon(t *testing.T) {
	if os.Getenv("STUDIO_WINDOWS") == "" {
		t.Skip()
	}
	svg, _ := os.ReadFile("../hub/web/icon.svg")
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/icon.svg" {
			w.Header().Set("Content-Type", "image/svg+xml")
			w.Write(svg)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<!doctype html><title>GORILLAGEAR Studio</title><link rel=icon href=icon.svg><script>setInterval(()=>fetch('/ping').catch(()=>location.reload()),2000)</script>Here`))
	})
	l, _ := net.Listen("tcp", "127.0.0.1:18070")
	s := &http.Server{Handler: h}
	go s.Serve(l)
	p := &Pages{Dir: t.TempDir()}
	a := "http://127.0.0.1:18070/"
	p.Open(a, "", nil)
	for i := range 6 {
		time.Sleep(700 * time.Millisecond)
		if i < 3 {
			shot(t, fmt.Sprint("today-opening-", i))
		}
	}
	shot(t, "today-open")
	s.Close()
	time.Sleep(6 * time.Second)
	shot(t, "today-hub-gone")
	p.open[p.profile(a)].close()
	time.Sleep(2 * time.Second)
	p.Look = Look{ID: "GORILLAGEAR.Studio", Name: "GORILLAGEAR Studio", Program: os.Getenv("STUDIO_EXE"), Args: "--installed"}
	l, _ = net.Listen("tcp", "127.0.0.1:18070")
	s = &http.Server{Handler: h}
	go s.Serve(l)
	p.Open(a, "", nil)
	for i := range 6 {
		time.Sleep(700 * time.Millisecond)
		if i < 3 {
			shot(t, fmt.Sprint("new-opening-", i))
		}
	}
	shot(t, "new-open")
	s.Close()
	time.Sleep(6 * time.Second)
	shot(t, "new-hub-gone")
	p.open[p.profile(a)].close()
	time.Sleep(2 * time.Second)
}
