// GORILLAGEAR Studio's hub: one light program that shows what your apps and
// shoots are doing. The same program runs on a Raspberry Pi, Windows and a Mac.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/hub"
	"github.com/sleeypyshoes/gorillagear-studio/internal/kit"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func main() {
	log.SetFlags(log.Ltime)
	// Before anything else: the closed-off runner of one kit plug-in, which must not find the hub's folder or its settings
	if len(os.Args) == 2 && os.Args[1] == kit.Option {
		if kit.Run(os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		return
	}
	var (
		dir       = flag.String("dir", "", "shared Studio folder, instead of the usual one")
		port      = flag.Int("port", hub.DefaultPort, "first port to try")
		kind      = flag.String("kind", suite.Kind(), "treat this machine as pi, windows, mac or linux (for testing)")
		name      = flag.String("machine", suite.MachineName(), "this machine's name")
		installed = flag.Bool("installed", false, "leave the notes that let other apps find the hub (set by the installer)")
		service   = flag.Bool("service", false, "run without opening a window")
		window    = flag.Bool("window", false, "open in a window (the default)")
		full      = flag.Bool("fullscreen", false, "open full screen")
		closing   = flag.Bool("close-parts", false, "close the suite's apps on this machine for an installer: ends with 0 once they are, 3 if one is busy, 4 if one has to be closed by hand")
		updated   = flag.Int("updated", 0, "started by an update, in place of the hub with this process number (-1 if that has gone)")
		version   = flag.Bool("version", false, "print the version")
	)
	flag.Parse()
	var asked *bool // nil: neither was said
	if *full || *window {
		asked = full
	}
	if *version {
		fmt.Println(hub.Version)
		return
	}
	if *dir == "" {
		d, err := suite.DefaultDir()
		if err != nil {
			log.Fatal(err)
		}
		*dir = d
	}

	if *closing {
		os.Exit(closeParts(*dir, *kind))
	}
	if *updated > 0 {
		suite.WaitUntilGone(*updated, 20*time.Second)
	}

	// Started again: show the hub that is already open instead of a second one.
	if p, ok := alreadyOpen(*dir, *port); ok && !(*installed && runtime.GOOS == "darwin" && replaced(p)) {
		log.Print("The hub is already open")
		if *service || *updated != 0 {
			return
		}
		if err := showOpen(p, asked); err != nil {
			log.Printf("Open %s/ in a browser", suite.LocalURL(p))
		}
		return
	}

	h := hub.New(*dir, *kind, *name)
	h.ShootsOnPhone()
	h.ProjectsSomewhereEasy()
	if err := h.Listen(*port); err != nil {
		log.Fatalf("No free port from %d: %v", *port, err)
	}
	log.Printf("GORILLAGEAR Studio %s is at %s", hub.Version, suite.LocalURL(h.Port()))
	if *installed {
		launch := []string{}
		if exe, err := os.Executable(); err == nil && !*service {
			launch = []string{exe, "-installed"}
		}
		done, err := suite.Register(*dir, suite.Entry{Manifest: h.Manifest(), InstalledAt: time.Now().Format(time.RFC3339), Launch: launch, KitRunner: h.KitRunner()},
			suite.Running{Port: h.Port(), PID: os.Getpid()})
		if err != nil {
			log.Printf("Other apps can't find the hub: %v", err)
		} else {
			defer done()
		}
	}
	// After an update the window that asked for it is still there, and comes back by itself.
	if !*service && (*updated == 0 || !h.SeenWithin(12*time.Second)) {
		if err := h.Show(asked); err != nil {
			log.Printf("Open %s/ in a browser", suite.LocalURL(h.Port()))
		}
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	select {
	case <-stop:
	case <-h.Replaced: // an update has gone in, and the new one waits for this one to end
	}
	h.Close()
}

// closeParts tells an installer whether it can go on. What it prints is for the person.
func closeParts(dir, kind string) int {
	c := suite.CloseParts(context.Background(), dir, kind)
	switch {
	case len(c.Busy) > 0:
		fmt.Println(hub.StillBusy(c))
		return 3
	case len(c.Open) > 0:
		fmt.Println(hub.StillOpen(c))
		return 4
	}
	return 0
}

// showOpen asks the hub that is already open to bring its window back.
func showOpen(port int, full *bool) error {
	ask, _ := json.Marshal(map[string]*bool{"fullscreen": full})
	client := http.Client{Timeout: 15 * time.Second}
	r, err := client.Post(suite.LocalURL(port)+"/api/window/show", "application/json", bytes.NewReader(ask))
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return errors.New(r.Status)
	}
	return nil
}

// replaced ends a hub of another version, so that this one takes its place. On a Mac an installer doesn't end the one that is
// open; on Windows it does.
func replaced(port int) bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	p, err := suite.Ping(ctx, suite.LocalURL(port))
	if err != nil || p.Version == hub.Version || p.PID <= 1 {
		return false
	}
	process, err := os.FindProcess(p.PID)
	if err != nil || process.Signal(syscall.SIGTERM) != nil {
		return false
	}
	suite.WaitUntilGone(p.PID, 10*time.Second)
	return true
}

func alreadyOpen(dir string, port int) (int, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	ports := []int{port}
	if p := suite.RunningPort(dir, "hub"); p > 0 {
		ports = []int{p, port}
	}
	for _, p := range ports {
		if pong, err := suite.Ping(ctx, suite.LocalURL(p)); err == nil && pong.ID == "hub" {
			return p, true
		}
	}
	return 0, false
}
