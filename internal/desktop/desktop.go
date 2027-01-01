// Package desktop opens programs, web pages and files on this machine's screen.
package desktop

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// HasScreen says whether a window can be opened from here. A service started
// before anyone signs in on a Pi has no screen to use, and the app on a phone
// can't open a second one: its page goes there itself.
func HasScreen() bool {
	switch runtime.GOOS {
	case "ios", "android":
		return false
	case "linux":
	default:
		return true
	}
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}

// Start runs a program and leaves it running after the hub closes.
func Start(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = filepath.Dir(name)
	if !filepath.IsAbs(name) {
		cmd.Dir = ""
	}
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

// Last runs a program with no window and gives the last line it wrote once it has ended, however it ended.
func Last(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = filepath.Dir(name)
	detach(cmd)
	said, err := cmd.Output()
	said = bytes.TrimSpace(said)
	if len(said) == 0 {
		return "", err
	}
	return string(said[bytes.LastIndexByte(said, '\n')+1:]), nil
}

// Lines runs a program with no window and gives each line as it is written, until it has ended.
func Lines(each func(string), name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = filepath.Dir(name)
	detach(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	lines := bufio.NewScanner(out)
	lines.Buffer(nil, 4<<20)
	for lines.Scan() {
		each(lines.Text())
	}
	io.Copy(io.Discard, out) // after a line that is too long, so that it can still end
	return cmd.Wait()
}

// Run runs a program that may end this one, and waits for it otherwise.
func Run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = filepath.Dir(name)
	detach(cmd)
	return cmd.Run()
}

var errNoScreen = errors.New("no screen")

// File opens a file or folder with whatever the system uses for it.
func File(path string) error {
	if !HasScreen() {
		return errNoScreen
	}
	return openWithSystem(path)
}

func openWithSystem(target string) error {
	switch runtime.GOOS {
	case "windows":
		return Start("rundll32", "url.dll,FileProtocolHandler", target)
	case "darwin":
		return Start("open", target)
	}
	return Start("xdg-open", target)
}

func browser() string {
	var names []string
	switch runtime.GOOS {
	case "windows":
		for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")} {
			if base != "" {
				names = append(names, filepath.Join(base, `Microsoft\Edge\Application\msedge.exe`), filepath.Join(base, `Google\Chrome\Application\chrome.exe`))
			}
		}
	case "darwin":
		home, _ := os.UserHomeDir()
		for _, n := range []string{"Google Chrome", "Microsoft Edge", "Chromium"} {
			for _, apps := range []string{"/Applications", filepath.Join(home, "Applications")} {
				names = append(names, filepath.Join(apps, n+".app", "Contents", "MacOS", n))
			}
		}
	default:
		names = []string{"chromium", "chromium-browser", "google-chrome", "microsoft-edge"}
	}
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}
