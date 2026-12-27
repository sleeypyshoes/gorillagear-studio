package desktop

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// A Pi with no desktop has a screen all the same when a prompter is plugged
// in: one program shows PiPrompter there, and Studio, started as a service,
// isn't told of it. It is found by the socket that program listens on.

// Nobody may be at that screen to press Allow, or anything else.
var kioskArgs = []string{"--ozone-platform=wayland", "--noerrdialogs", "--disable-session-crashed-bubble", "--password-store=basic",
	"--autoplay-policy=no-user-gesture-required", "--auto-accept-camera-and-microphone-capture"}

// Replaced in tests.
var plugs = "/sys/class/drm/card*-*/status"

// HasKiosk says whether a page can be put on such a screen.
func HasKiosk() bool { return !HasScreen() && kioskScreen() != nil }

// kioskScreen is what a program has to be told to show itself there, or nil.
func kioskScreen() []string {
	if runtime.GOOS != "linux" || !pluggedIn() {
		return nil
	}
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = filepath.Join("/run/user", strconv.Itoa(os.Getuid()))
	}
	found, _ := filepath.Glob(filepath.Join(dir, "wayland-*"))
	for _, path := range found {
		if strings.HasSuffix(path, ".lock") {
			continue
		}
		c, err := net.DialTimeout("unix", path, time.Second) // one left behind answers nobody
		if err != nil {
			continue
		}
		c.Close()
		return []string{"XDG_RUNTIME_DIR=" + dir, "WAYLAND_DISPLAY=" + filepath.Base(path)}
	}
	return nil
}

// pluggedIn is false only if this machine says that none of its sockets has a screen in it.
func pluggedIn() bool {
	found, _ := filepath.Glob(plugs)
	for _, path := range found {
		if said, _ := os.ReadFile(path); strings.TrimSpace(string(said)) == "connected" {
			return true
		}
	}
	return len(found) == 0
}
