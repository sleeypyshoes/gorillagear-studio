package hub

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/desktop"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Studio is updated in one go, with every part that came with it, by running the one installer again. The way back is the same
// installer of the release before.

const (
	firstWhole = "0.9.0"          // the installers before this one can't be run over a newer Studio
	lookEvery  = 30 * time.Minute // while a page is open. GitHub answers 60 questions an hour from one address, for every app there
	lookAgain  = 10 * time.Minute // after one that failed
	lookOpened = 5 * time.Minute  // Studio was opened, and hasn't looked for this long. On Windows it runs on without its window
	lookAsked  = 10 * time.Second // the person pressed the button
	mostToGet  = 3 << 30
)

var releasesPage = "https://api.github.com/repos/sleeypyshoes/gorillagear-studio/releases?per_page=20"

// Update is what the page shows of it.
type Update struct {
	Version string `json:"version,omitempty"` // a newer one that is out
	Notes   string `json:"notes,omitempty"`   // what is new in it
	Back    string `json:"back,omitempty"`    // the one before this
	Doing   string `json:"doing,omitempty"`   // "getting", then "installing"
	Percent int    `json:"percent,omitempty"`
	Problem string `json:"problem,omitempty"`
	Done    string `json:"done,omitempty"`   // it has just gone in
	Looked  bool   `json:"looked"`           // it knows which is the newest
	Unsure  bool   `json:"unsure,omitempty"` // the last look failed
}

type release struct {
	version, page, file, sum string
	size                     int64
}

type updating struct {
	mu       sync.Mutex
	now      Update
	releases []release
	next     time.Time // when to look again
	looking  sync.Mutex
	tried    time.Time // when it last looked, whatever came of it. Only with looking held
	until    time.Time // when to stop saying it is done
	settling bool      // the last one hasn't proved itself yet
}

func (u *updating) busy() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.now.Doing != ""
}

func (u *updating) set(change func(*Update)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	change(&u.now)
}

// installer is how Studio is installed on this kind of machine. With no ending it can't update itself: it wasn't installed by the
// one installer, or something else looks after it.
type installer struct {
	ending   string // of the installer's name
	releases string // where they are listed
	run      func(file string, back bool) error
	first    string // the oldest it can go back to

	// Only on a Raspberry Pi (update_pi.go), which has no run
	folder  string // where the versions are
	prepare func(file string) error
}

func thisInstaller(kind string) installer {
	exe, err := os.Executable()
	if err != nil {
		return installer{}
	}
	in := installer{releases: releasesPage, first: firstWhole}
	if pi, ok := onPi(exe); ok {
		return pi
	}
	switch {
	case runtime.GOOS == "windows" && kind == suite.Windows:
		if _, err := os.Stat(filepath.Join(filepath.Dir(exe), "unins000.exe")); err != nil {
			return installer{}
		}
		in.ending, in.run = ".exe", runSetup
	case runtime.GOOS == "darwin" && kind == suite.Mac:
		if !strings.HasPrefix(exe, "/Applications/") {
			return installer{}
		}
		in.ending, in.run = "-mac-intel.pkg", runPackage
		if runtime.GOARCH == "arm64" {
			in.ending = "-mac-apple.pkg"
		}
	default:
		return installer{}
	}
	return in
}

// runSetup only comes back if Setup didn't get as far as closing this program.
func runSetup(file string, back bool) error {
	args := []string{"/SILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/RELAUNCH=1"}
	if back {
		args = append(args, "/GOBACK=1")
	}
	return desktop.Run(file, args...)
}

const asRoot = `on run argv
do shell script "/usr/sbin/installer -target / -pkg " & quoted form of item 1 of argv & " -applyChoiceChangesXML " & quoted form of item 2 of argv with prompt "GORILLAGEAR Studio is being updated." with administrator privileges
end run`

// runPackage puts in the parts that are there already, and no others.
func runPackage(file string, _ bool) error {
	var choices strings.Builder
	held := suite.Held()
	for _, id := range []string{"piprompter", "multicam", "anysync"} {
		on := 0
		for _, h := range held {
			if h == id {
				on = 1
			}
		}
		fmt.Fprintf(&choices, "<dict><key>choiceIdentifier</key><string>%s</string><key>choiceAttribute</key><string>selected</string><key>attributeSetting</key><integer>%d</integer></dict>\n", id, on)
	}
	picked := file + ".choices.xml"
	if err := suite.WriteFile(picked, []byte("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<plist version=\"1.0\"><array>\n"+choices.String()+"</array></plist>\n")); err != nil {
		return err
	}
	defer os.Remove(picked)
	if said, err := exec.Command("/usr/bin/osascript", "-e", asRoot, file, picked).CombinedOutput(); err != nil {
		if strings.Contains(string(said), "-128") {
			return errors.New("The update was cancelled. Nothing was changed.")
		}
		log.Printf("the installer: %s", said)
		return errors.New("The update didn't go in. Try again, or download Studio again.")
	}
	return nil
}

// updateNow is the update as it stands, for a page that may start it. It looks for a new one now and then, while someone is there.
func (h *Hub) updateNow() *Update {
	if h.installer.ending == "" {
		return nil
	}
	u := &h.updating
	u.mu.Lock()
	defer u.mu.Unlock()
	if time.Now().After(u.next) {
		u.next = time.Now().Add(lookAgain)
		go h.lookUnless(lookAsked)
	}
	if u.now.Done != "" && time.Now().After(u.until) {
		u.now.Done = ""
	}
	now := u.now
	return &now
}

// lookNow is for a page that was just opened, and for the button in Settings. It answers once it knows.
func (h *Hub) lookNow(r *http.Request) (*Update, error) {
	var ask struct {
		Opened bool `json:"opened"`
	}
	if err := body(r, &ask); err != nil {
		return nil, err
	}
	if !h.mayUpdate(r) || h.installer.ending == "" {
		return nil, problem(http.StatusForbidden, "Update Studio on the machine itself.")
	}
	if ask.Opened {
		h.lookUnless(lookOpened)
	} else {
		h.lookUnless(lookAsked)
	}
	return h.updateNow(), nil
}

// lookUnless looks, unless it did so this recently. One that is looking already is waited for.
func (h *Hub) lookUnless(recent time.Duration) {
	u := &h.updating
	u.looking.Lock()
	defer u.looking.Unlock()
	if time.Since(u.tried) < recent {
		return
	}
	h.look()
	u.tried = time.Now()
}

func (h *Hub) look() {
	found, err := listReleases(h.installer)
	u := &h.updating
	u.mu.Lock()
	defer u.mu.Unlock()
	if err != nil {
		log.Printf("looking for a new version: %v", err)
		u.now.Unsure, u.next = true, time.Now().Add(lookAgain)
		return
	}
	u.now.Looked, u.now.Unsure = true, false
	u.releases, u.next = found, time.Now().Add(lookEvery)
	u.now.Version, u.now.Notes, u.now.Back = "", "", ""
	for _, r := range found { // newest first
		switch {
		case suite.Newer(r.version, Version) && u.now.Version == "":
			u.now.Version, u.now.Notes = r.version, r.page
		case suite.Newer(Version, r.version) && !suite.Newer(h.installer.first, r.version):
			// On a Pi the way back is the version that is still there. The newest before this one may never have been on it.
			kept := h.installer.folder != "" && h.installer.isReady(r.version)
			if u.now.Back == "" || kept {
				u.now.Back = r.version
			}
			if kept {
				return
			}
		}
	}
}

var numbered = regexp.MustCompile(`^\d+(\.\d+){1,3}$`)

func listReleases(in installer) ([]release, error) {
	req, err := http.NewRequest("GET", in.releases, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "gorillagear-studio")
	res, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New(res.Status)
	}
	var list []struct {
		Tag    string `json:"tag_name"`
		Page   string `json:"html_url"`
		Draft  bool   `json:"draft"`
		Early  bool   `json:"prerelease"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
			Size   int64  `json:"size"`
		} `json:"assets"`
	}
	if err := suite.ReadJSON(res.Body, &list); err != nil {
		return nil, err
	}
	var found []release
	for _, l := range list {
		version := strings.TrimPrefix(l.Tag, "v")
		if l.Draft || l.Early || !numbered.MatchString(version) {
			continue
		}
		for _, a := range l.Assets {
			sum, ok := strings.CutPrefix(a.Digest, "sha256:")
			if ok && strings.HasSuffix(a.Name, in.ending) && a.Size > 0 && a.Size < mostToGet {
				found = append(found, release{version: version, page: l.Page, file: a.URL, sum: sum, size: a.Size})
				break
			}
		}
	}
	for i := range found { // GitHub lists them by date
		for j := i; j > 0 && suite.Newer(found[j].version, found[j-1].version); j-- {
			found[j], found[j-1] = found[j-1], found[j]
		}
	}
	return found, nil
}

// update puts in another version, once every part has been closed. Nothing is closed while one is in the middle of something.
func (h *Hub) update(r *http.Request) error {
	var ask struct {
		Version string `json:"version"`
	}
	if err := body(r, &ask); err != nil {
		return err
	}
	if !h.mayUpdate(r) || h.installer.ending == "" {
		return problem(http.StatusForbidden, "Update Studio on the machine itself.")
	}
	u := &h.updating
	u.mu.Lock()
	defer u.mu.Unlock()
	if h.midRecording() {
		return problem(http.StatusConflict, midInterview)
	}
	if h.rescue.busy() {
		return problem(http.StatusConflict, busyRescuing)
	}
	if h.syncJobs.busy() {
		return problem(http.StatusConflict, busySyncing)
	}
	if u.now.Doing != "" || u.settling {
		return problem(http.StatusConflict, "An update is going in already.")
	}
	for _, to := range u.releases {
		if to.version == ask.Version && (ask.Version == u.now.Version || ask.Version == u.now.Back) {
			u.now.Doing, u.now.Percent, u.now.Problem = "getting", 0, ""
			go h.putIn(to)
			return nil
		}
	}
	return problem(http.StatusNotFound, "That version isn't there.")
}

func (h *Hub) putIn(to release) {
	err := h.getAndRun(to)
	if err == nil {
		close(h.Replaced)
		return
	}
	log.Printf("update to %s: %v", to.version, err)
	h.updating.set(func(u *Update) { u.Doing, u.Percent, u.Problem = "", 0, err.Error() })
}

func (h *Hub) getAndRun(to release) error {
	// Asked before the download as well, so that nobody waits for one that can't go in.
	if c := suite.CanClose(context.Background(), h.Dir, h.Kind); len(c.Busy) > 0 {
		return errors.New(StillBusy(c))
	} else if len(c.Open) > 0 {
		return errors.New(StillOpen(c))
	}
	if h.installer.folder != "" && h.installer.isReady(to.version) { // the way back, as a rule
		return h.swap(to.version)
	}
	folder := filepath.Join(h.Dir, "update")
	file := filepath.Join(folder, "GORILLAGEAR-Studio-"+to.version+h.installer.ending)
	if !isFile(file, to.sum) {
		os.RemoveAll(folder) // the last one's
		if err := h.get(to, file); err != nil {
			os.Remove(file)
			return err
		}
	}
	if h.installer.folder != "" {
		if err := h.installer.prepare(file); err != nil {
			return err
		}
		return h.swap(to.version)
	}
	if !h.editing.TryLock() { // nothing is begun in Premiere from here on, either
		return errors.New("An AI is changing a timeline in Premiere. Try again once it has finished.")
	}
	defer h.editing.Unlock()
	h.starting.Lock() // a section that is opening now is waited for, and none opens from here on
	defer h.starting.Unlock()
	if h.midRecording() { // it began while the update was fetched
		return errors.New(midInterview)
	}
	if h.rescue.busy() {
		return errors.New(busyRescuing)
	}
	if h.syncJobs.busy() {
		return errors.New(busySyncing)
	}
	if c := suite.CloseParts(context.Background(), h.Dir, h.Kind); len(c.Busy) > 0 {
		return errors.New(StillBusy(c))
	} else if len(c.Open) > 0 {
		return errors.New(StillOpen(c))
	}
	h.updating.set(func(u *Update) { u.Doing = "installing" })
	note := h.updateNote()
	suite.WriteJSON(note, updateNote{To: to.version})
	if err := h.installer.run(file, suite.Newer(Version, to.version)); err != nil {
		os.Remove(note)
		return err
	}
	exe, err := os.Executable()
	if err == nil {
		err = h.start(exe, "--installed", fmt.Sprintf("--updated=%d", os.Getpid()))
	}
	if err != nil {
		return errors.New("The update is in. Close Studio and open it again.")
	}
	return nil
}

func (h *Hub) get(to release, file string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return errors.New("The update couldn't be saved. Is the disk full?")
	}
	lost := errors.New("The download stopped. Check your internet, then try again.")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", to.file, nil)
	if err != nil {
		return lost
	}
	req.Header.Set("User-Agent", "gorillagear-studio")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return lost
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return lost
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o700)
	if err != nil {
		return errors.New("The update couldn't be saved. Is the disk full?")
	}
	defer f.Close()
	sum, part, got := sha256.New(), make([]byte, 1<<20), int64(0)
	for {
		n, err := res.Body.Read(part)
		if n > 0 {
			if _, bad := f.Write(part[:n]); bad != nil {
				return errors.New("The update couldn't be saved. Is the disk full?")
			}
			sum.Write(part[:n])
			got += int64(n)
			h.updating.set(func(u *Update) { u.Percent = int(min(99, got*100/to.size)) })
		}
		if err == io.EOF {
			break
		}
		if err != nil || got > to.size {
			return lost
		}
	}
	if hex.EncodeToString(sum.Sum(nil)) != to.sum {
		return errors.New("The download wasn't the file it should be, so it wasn't used. Try again.")
	}
	return nil
}

func isFile(path, sum string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	is := sha256.New()
	_, err = io.Copy(is, f)
	return err == nil && hex.EncodeToString(is.Sum(nil)) == sum
}

func (h *Hub) updateNote() string { return filepath.Join(h.Dir, "updating.json") }

// afterUpdate says how the last one went, if this hub was started by it.
func (h *Hub) afterUpdate() {
	var was updateNote
	f, err := os.Open(h.updateNote())
	if err != nil {
		return
	}
	suite.ReadJSON(f, &was)
	f.Close()
	if was.From != "" && was.To == Version && h.installer.folder != "" {
		was.Tries++
		suite.WriteJSON(h.updateNote(), was)
		h.updating.settling = true
		go h.settle(was, settleFor)
		return
	}
	os.Remove(h.updateNote())
	if was.To == Version {
		os.RemoveAll(filepath.Join(h.Dir, "update"))
		h.updating.now.Done, h.updating.until = Version, time.Now().Add(3*time.Minute)
	} else if was.To != "" {
		h.updating.now.Problem = "The update didn't go in, so Studio is as it was. Try again."
	}
}

var partNames = map[string]string{"piprompter": "Prompter", "multicam": "Cameras", "anysync": "Sync"}

const midInterview = "A podcast or an interview is being recorded. Try again once it has finished."

func (h *Hub) midRecording() bool { return h.guests.room.Busy() || h.podcast.recording() }

// StillBusy says why an update or an installer has to wait.
func StillBusy(c suite.Closed) string {
	a := c.Busy[0]
	name := partNames[a.ID]
	if name == "" {
		name = a.Name
	}
	doing := map[string]string{"recording": "is recording", "prompting": "is running a script", "copying": "is copying files", "uploading": "is uploading"}[c.What]
	if doing == "" {
		doing = "is still working"
	}
	return fmt.Sprintf("%s %s, so nothing was changed. Try again once it has finished.", name, doing)
}

// StillOpen says which windows the person has to close.
func StillOpen(c suite.Closed) string {
	var names []string
	for _, a := range c.Open {
		names = append(names, a.Name)
	}
	return fmt.Sprintf("Close %s first, then try again.", strings.Join(names, " and "))
}
