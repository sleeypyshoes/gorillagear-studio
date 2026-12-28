package desktop

import (
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

// Front brings a page's window that is open already to the front, as it was left. title is what the page calls itself. With
// browsers, one of the person's own browser's windows will do, if that page is the tab in front there. False where there is
// none, or this machine lets no program do that: then it is still where it was.
func (p *Pages) Front(address, title string, browsers bool) bool {
	switch runtime.GOOS {
	case "windows": // by its title, as the hub may have been started again since it was opened
		return raise(title, browsers)
	case "darwin":
		p.mu.Lock()
		was := p.open[p.profile(address)]
		p.mu.Unlock()
		if was == nil {
			return false
		}
		select {
		case <-was.done:
			return false
		default:
		}
		script := `ObjC.import("AppKit"); $.NSRunningApplication.runningApplicationWithProcessIdentifier(` + strconv.Itoa(was.cmd.Process.Pid) + `).activateWithOptions(3)`
		said, err := exec.Command("osascript", "-l", "JavaScript", "-e", script).Output()
		return err == nil && strings.TrimSpace(string(said)) == "true"
	}
	return false
}

// isPage says whether a window with this title shows the page: a window of its own has just the page's title, and a browser
// adds its own name, and Edge how many tabs there are.
func isPage(window, title string, browsers bool) bool {
	rest, ok := strings.CutPrefix(window, title)
	if !ok {
		return false
	}
	return rest == "" || browsers && (strings.HasPrefix(rest, " - ") || strings.HasPrefix(rest, " – ") || strings.HasPrefix(rest, " — ") || strings.HasPrefix(rest, " and "))
}

// Link opens a web page in the browser that this machine opens links with.
func Link(address string) error {
	if !HasScreen() {
		return errNoScreen
	}
	letFront()
	return openWithSystem(address)
}
