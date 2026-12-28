package hub

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// On a Raspberry Pi every version has a folder of its own, versions/<version>, and "current" says which one runs
// (packaging/pi/install.sh). A new one is got ready beside it while everything carries on. Then "current" changes, the parts are
// asked to close, and the Pi's services start the new ones. No password is needed, and the way back is the folder that was there.

const (
	firstOnPi = "0.11.0"        // the first that was put on in this way
	settleFor = 4 * time.Minute // for the parts to be back
	mostTries = 3               // starts of a new version before it is given up
)

// updateNote is updating.json: an update that is going in.
type updateNote struct {
	To    string   `json:"to"`
	From  string   `json:"from,omitempty"` // on a Pi, where it is what to go back to
	Parts []string `json:"parts,omitempty"`
	Tries int      `json:"tries,omitempty"`
}

func onPi(exe string) (installer, bool) {
	if runtime.GOOS != "linux" {
		return installer{}, false
	}
	versions := filepath.Dir(filepath.Dir(exe))
	base := filepath.Dir(versions)
	if filepath.Base(versions) != "versions" || !numbered.MatchString(filepath.Base(filepath.Dir(exe))) {
		return installer{}, false
	}
	if _, err := os.Readlink(filepath.Join(base, "current")); err != nil {
		return installer{}, false
	}
	return installer{ending: "-pi.tar.gz", releases: releasesPage, first: firstOnPi, folder: base, prepare: func(file string) error { return prepareOnPi(base, file) }}, true
}

// prepareOnPi makes a version ready without touching the one that runs, and out of the way of anything that does.
func prepareOnPi(base, file string) error {
	bad := errors.New("The update couldn't be made ready, so nothing was changed. Check your internet and the free space, then try again.")
	unpacked := filepath.Join(filepath.Dir(file), "unpacked")
	if err := os.MkdirAll(unpacked, 0o700); err != nil {
		return bad
	}
	if said, err := exec.Command("tar", "-xzf", file, "-C", unpacked, "--strip-components=1").CombinedOutput(); err != nil {
		log.Printf("unpacking: %s", said)
		return bad
	}
	c := exec.Command("nice", "-n", "19", "bash", filepath.Join(unpacked, "install.sh"), "prepare")
	c.Env = append(os.Environ(), "GORILLAGEAR_STUDIO_APP="+base)
	if said, err := c.CombinedOutput(); err != nil {
		log.Printf("install.sh: %s", said)
		return bad
	}
	return nil
}

func (in installer) isReady(version string) bool {
	_, err := os.Stat(filepath.Join(in.folder, "versions", version, ".ready"))
	return err == nil
}

func (in installer) point(version string) error {
	next := filepath.Join(in.folder, "current.new")
	os.Remove(next)
	if err := os.Symlink(filepath.Join("versions", version), next); err != nil {
		return err
	}
	return os.Rename(next, filepath.Join(in.folder, "current"))
}

// mayUpdate: on the machine itself. A Pi has no Studio window of its own as a rule, so there a device that came in with the PIN may too.
func (h *Hub) mayUpdate(r *http.Request) bool {
	if isLocal(r) {
		return true
	}
	required, _ := suite.PINRequired(h.Dir)
	return h.installer.folder != "" && required
}

// swap changes to a version that is ready. The parts come back by themselves.
func (h *Hub) swap(to string) error {
	if !h.editing.TryLock() {
		return errors.New("An AI is changing a timeline in Premiere. Try again once it has finished.")
	}
	defer h.editing.Unlock()
	if h.midRecording() {
		return errors.New(midInterview)
	}
	if h.rescue.busy() {
		return errors.New(busyRescuing)
	}
	h.starting.Lock()
	defer h.starting.Unlock()
	ctx := context.Background()
	if c := suite.CanClose(ctx, h.Dir, h.Kind); len(c.Busy) > 0 {
		return errors.New(StillBusy(c))
	}
	note := updateNote{To: to, From: Version}
	h.forgetApps()
	held := suite.Held()
	for _, a := range h.Apps(ctx) {
		if a.Running && a.ID != "anysync" && slices.Contains(held, a.ID) { // AnySync only starts when it is wanted
			note.Parts = append(note.Parts, a.ID)
		}
	}
	if err := suite.WriteJSON(h.updateNote(), note); err != nil {
		return errors.New("The update couldn't be saved. Is the disk full?")
	}
	if err := h.installer.point(to); err != nil {
		os.Remove(h.updateNote())
		return errors.New("The update didn't go in, so nothing was changed. Try again.")
	}
	h.updating.set(func(u *Update) { u.Doing = "installing" })
	if c := suite.CloseParts(ctx, h.Dir, h.Kind); len(c.Busy) > 0 { // it began something just now
		h.installer.point(Version)
		os.Remove(h.updateNote())
		return errors.New(StillBusy(c))
	}
	return nil
}

// settle sees that every part came back after an update, and goes back to the version before if one didn't.
func (h *Hub) settle(was updateNote, most time.Duration) {
	back := func() {
		log.Printf("%s didn't start as it should, so it is back to %s", Version, was.From)
		if err := h.installer.point(was.From); err != nil {
			log.Print(err)
			return
		}
		// The one before finds this note, and says that the update didn't go in.
		suite.WriteJSON(h.updateNote(), updateNote{To: Version})
		suite.CloseParts(context.Background(), h.Dir, h.Kind)
		close(h.Replaced)
	}
	if was.Tries > mostTries {
		back()
		return
	}
	for until := time.Now().Add(most); ; {
		if h.allBack(was.Parts) {
			break
		}
		if time.Now().After(until) {
			back()
			return
		}
		select {
		case <-h.closed:
			return // the note is still there, so the next start carries on
		case <-time.After(time.Second):
		}
	}
	os.Remove(h.updateNote())
	os.RemoveAll(filepath.Join(h.Dir, "update"))
	h.installer.tidy(Version, was.From)
	h.updating.mu.Lock()
	h.updating.settling = false
	h.updating.now.Done, h.updating.until = Version, time.Now().Add(3*time.Minute)
	h.updating.mu.Unlock()
}

func (h *Hub) allBack(parts []string) bool {
	h.forgetApps()
	apps := h.Apps(context.Background())
	for _, id := range parts {
		if a, ok := find(apps, id); !ok || !a.Running || a.Version != suite.HeldVersion(id) {
			return false
		}
	}
	return true
}

// tidy keeps this version and the one to go back to.
func (in installer) tidy(keep ...string) {
	found, _ := os.ReadDir(filepath.Join(in.folder, "versions"))
	for _, f := range found {
		if numbered.MatchString(f.Name()) && !slices.Contains(keep, f.Name()) {
			os.RemoveAll(filepath.Join(in.folder, "versions", f.Name()))
		}
	}
}
