package desktop

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestTheKioskScreen(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only a Pi has one")
	}
	dir, was := t.TempDir(), plugs
	defer func() { plugs = was }()
	plugs = filepath.Join(dir, "card*-*")
	for _, name := range []string{"DISPLAY", "WAYLAND_DISPLAY"} {
		t.Setenv(name, "")
	}
	t.Setenv("XDG_RUNTIME_DIR", dir)
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("wayland-0", "")
	write("wayland-1.lock", "")
	if HasKiosk() {
		t.Error("found where nothing is listening")
	}
	l, err := net.Listen("unix", filepath.Join(dir, "wayland-1"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if got := kioskScreen(); !slices.Equal(got, []string{"XDG_RUNTIME_DIR=" + dir, "WAYLAND_DISPLAY=wayland-1"}) || !HasKiosk() {
		t.Error(got)
	}
	write("card1-HDMI-A-1", "disconnected\n")
	if HasKiosk() {
		t.Error("found with nothing plugged in")
	}
	write("card1-HDMI-A-2", "connected\n")
	if !HasKiosk() {
		t.Error("not found with a screen plugged in")
	}
	t.Setenv("DISPLAY", ":0")
	if HasKiosk() {
		t.Error("a desktop was taken for one")
	}
}
