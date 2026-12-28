package desktop

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// With a real window, in the browser that Studio's own uses.
func TestAWindowComesBackAsItWas(t *testing.T) {
	if os.Getenv("STUDIO_WINDOWS") == "" {
		t.Skip("opens windows: set STUDIO_WINDOWS to do it")
	}
	const title = "GORILLAGEAR Studio"
	loads := make(chan bool, 9)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			loads <- true
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<!doctype html><title>" + title + "</title>Here"))
	}))
	defer s.Close()
	p := &Pages{Dir: t.TempDir()}
	if p.Front(s.URL+"/", title, false) {
		t.Fatal("there is none yet")
	}
	if err := p.Open(s.URL+"/", "", nil); err != nil {
		t.Fatal(err)
	}
	defer func() {
		p.open[p.profile(s.URL+"/")].close()
		time.Sleep(2 * time.Second) // it lets go of its folder
	}()
	var there []uintptr
	for i := 0; len(there) == 0 && i < 300; i++ {
		time.Sleep(100 * time.Millisecond)
		there = pageWindows(title, false)
	}
	if len(there) != 1 {
		t.Fatal("windows:", len(there))
	}
	showWindow.Call(there[0], 6) // minimised
	time.Sleep(time.Second)
	if small, _, _ := isIconic.Call(there[0]); small == 0 {
		t.Fatal("it wasn't minimised")
	}
	again := &Pages{Dir: p.Dir} // as after the hub was started again
	if !again.Front(s.URL+"/", title, false) {
		t.Error("it wasn't brought back")
	}
	time.Sleep(time.Second)
	front, _, _ := user32.NewProc("GetForegroundWindow").Call()
	if small, _, _ := isIconic.Call(there[0]); small != 0 || front != there[0] {
		t.Error("it isn't in front", small, front, there)
	}
	if now := pageWindows(title, false); len(now) != 1 || now[0] != there[0] || len(loads) != 1 {
		t.Error("it isn't the same window:", now, there, len(loads))
	}
}
