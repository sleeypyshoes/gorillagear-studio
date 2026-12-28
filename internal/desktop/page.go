package desktop

import (
	"cmp"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Pages keeps one window for each page: asked for again, that page's window
// closes and opens afresh in front, full screen or not as asked. A browser
// that has a window already would ignore --start-fullscreen and add a second.
type Pages struct {
	// Folder for the browser's window sizes and settings, one for each page:
	// what is asked for one must not depend on what else is open.
	Dir  string
	Look Look // of the windows, where there is a taskbar that can be told

	mu   sync.Mutex
	open map[string]*page
}

type page struct {
	cmd  *exec.Cmd
	done chan struct{}
	full bool
}

// Open shows a web page in its own window, without browser bars where a
// Chromium-based browser is installed, and in the usual browser otherwise.
// With full nil, the window is as it was asked for last time. first, if there
// is one, is an address that signs the window in and sends it on to the page.
func (p *Pages) Open(address, first string, full *bool) error {
	kiosk := []string(nil)
	if !HasScreen() {
		if kiosk = kioskScreen(); kiosk == nil {
			return errNoScreen
		}
	}
	b := browser()
	if b == "" && kiosk != nil {
		return errors.New("no browser")
	} else if b == "" {
		return openWithSystem(cmp.Or(first, address))
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	profile := p.profile(address)
	was := p.open[profile]
	next := &page{full: was != nil && was.full, done: make(chan struct{})}
	if full != nil {
		next.full = *full
	}
	if was != nil {
		was.close()
	} else {
		closeLeftOver(profile)
	}
	next.cmd = exec.Command(b, pageArgs(cmp.Or(first, address), profile, next.full)...)
	if kiosk != nil {
		next.cmd.Env = append(os.Environ(), kiosk...)
		next.cmd.Args = append(next.cmd.Args, kioskArgs...)
	}
	detach(next.cmd)
	if err := next.cmd.Start(); err != nil {
		return err
	}
	go func() { next.cmd.Wait(); close(next.done) }()
	if p.open == nil {
		p.open = map[string]*page{}
	}
	p.open[profile] = next
	p.Dress(address)
	return nil
}

func (p *Pages) profile(address string) string { return filepath.Join(p.Dir, profileName(address)) }

func pageArgs(address, profile string, full bool) []string {
	args := []string{"--app=" + address, "--user-data-dir=" + profile, "--no-first-run", "--no-default-browser-check"}
	if full {
		args = append(args, "--start-fullscreen")
	}
	return args
}

var plain = regexp.MustCompile(`[^A-Za-z0-9]+`)

func profileName(address string) string {
	if u, err := url.Parse(address); err == nil {
		address = u.Host + u.Path
	}
	return strings.Trim(plain.ReplaceAllString(address, "-"), "-")
}

// close asks the window to close as its own button does, so it keeps its size
// and place, and ends it only if it won't.
func (p *page) close() {
	select {
	case <-p.done:
		return
	default:
	}
	if runtime.GOOS == "windows" {
		cmd := exec.Command("taskkill", "/PID", strconv.Itoa(p.cmd.Process.Pid))
		detach(cmd)
		cmd.Run()
	} else {
		askToClose(p.cmd.Process)
	}
	select {
	case <-p.done:
	case <-time.After(6 * time.Second):
		p.cmd.Process.Kill()
		<-p.done
	}
}

// closeLeftOver closes a window from before the hub was restarted. The browser
// leaves its process number in a link, except on Windows.
func closeLeftOver(profile string) {
	link, err := os.Readlink(filepath.Join(profile, "SingletonLock"))
	if err != nil {
		return
	}
	pid, err := strconv.Atoi(link[strings.LastIndex(link, "-")+1:])
	if err != nil || pid <= 1 {
		return
	}
	ours := func() bool { // a number left behind may be anybody's by now
		said, _ := exec.Command("ps", "-ww", "-o", "command=", "-p", strconv.Itoa(pid)).Output()
		return strings.Contains(string(said), "--user-data-dir="+profile)
	}
	if !ours() {
		return
	}
	if proc, err := os.FindProcess(pid); err == nil {
		askToClose(proc)
		for i := 0; i < 30 && ours(); i++ {
			time.Sleep(200 * time.Millisecond)
		}
	}
}
