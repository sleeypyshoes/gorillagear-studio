// Standins pretends to be the three apps and one shoot, following the suite
// contract, so the hub can be tried without cameras, scripts or footage.
//
//	go run ./cmd/standins -dir /tmp/try
//	go run . -dir /tmp/try/studio -kind pi
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

type m = map[string]any

func main() {
	if len(os.Args) > 1 && os.Args[1] == "app" {
		opened(os.Args[2:])
		return
	}
	dir := flag.String("dir", "", "folder to make everything in (needed)")
	scene := flag.String("scene", "working", "working, moving, recording, queued, start, upload, ready, check, stopped, cutoff, filmed, days or empty")
	name := flag.String("machine", suite.MachineName(), "the machine doing the work")
	apps := flag.String("apps", "piprompter,multicam,anysync", "which apps to pretend to be")
	ai := flag.String("ai", "", "also pretend to be a local AI at this address, such as 127.0.0.1:11499")
	flag.Parse()
	if *dir == "" {
		log.Fatal("Say where with -dir")
	}
	root, err := filepath.Abs(*dir)
	must(err)
	studio, shoot := filepath.Join(root, "studio"), filepath.Join(root, "shoots", "2026-12-23 1733 Camera bag review")

	if *ai != "" {
		go fakeAI(*ai)
	}
	stop := []func(){}
	for _, id := range strings.Split(*apps, ",") {
		if id != "" {
			stop = append(stop, pretend(studio, root, id, *name, *scene == "recording"))
		}
	}
	must(suite.WriteJSON(filepath.Join(studio, "security.json"), m{"version": 1, "pin_required": false}))
	must(suite.WriteJSON(filepath.Join(studio, "shoots.json"), m{"version": 1, "folders": []string{filepath.Join(root, "shoots")}}))
	must(os.MkdirAll(filepath.Join(root, "shoots"), 0o755))
	if *scene != "empty" {
		film(shoot)
		jobs(shoot, *name, *scene, 0.58)
	}
	if *scene == "days" {
		days(filepath.Join(root, "shoots"), *name)
	}
	log.Printf("Ready. Try: go run . -dir %q -machine %s", studio, *name)

	end := make(chan os.Signal, 1)
	signal.Notify(end, os.Interrupt, syscall.SIGTERM)
	tick := time.NewTicker(time.Second)
	progress := 0.0
	for {
		select {
		case <-end:
			for _, f := range stop {
				f()
			}
			return
		case <-tick.C:
			if *scene == "working" || *scene == "recording" {
				jobs(shoot, *name, *scene, 0.58)
			}
			if *scene == "moving" {
				if progress += 0.1; progress > 1 {
					jobs(shoot, *name, "ready", 1)
				} else {
					jobs(shoot, *name, "working", progress)
				}
			}
		}
	}
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func pretend(studio, root, id, machine string, busy bool) func() {
	exe, err := os.Executable()
	must(err)
	e := suite.Entry{Manifest: suite.Manifest{Suite: 1, ID: id, Kind: "app", By: "GORILLAGEAR", API: 1, RunsOn: []string{"pi", "windows", "mac", "linux"},
		Window: &suite.Window{Desktop: true, Fullscreen: true}}, Launch: []string{exe, "app", filepath.Join(root, "opened.txt"), id}}
	switch id {
	case "piprompter":
		e.Name, e.Version = "PiPrompter", "1.1.0"
		e.Features = []suite.Feature{{ID: "captions", Name: "Live captions", Default: true}, {ID: "delivery", Name: "Send to Google Drive"},
			{ID: "tidy", Name: "Tidy reads", AI: "best", Sends: "Your script line and the words that were said"},
			{ID: "tidy-freestyle", Name: "Tidy freestyle takes", AI: "best", Sends: "The words that were said", Needs: []string{"assemblyai"}}}
	case "multicam":
		e.Name, e.Version, e.Launch = "Multicam", "0.16.0", []string{} // a service
		e.Features = []suite.Feature{{ID: "switching", Name: "Live switching", Default: true}, {ID: "monitoring", Name: "Monitoring tools", Default: true}}
	case "anysync": // no page yet, and closed
		e.Name, e.Version = "AnySync", "0.12.0"
		must(suite.WriteJSON(filepath.Join(studio, "apps", id+".json"), e))
		return func() {}
	default:
		log.Fatalf("No stand-in for %s", id)
	}

	l, err := net.Listen("tcp", ":0") // a different port each time, as when 8080 is taken
	must(err)
	port := l.Addr().(*net.TCPAddr).Port
	e.Serves = &suite.Serves{Port: port, Page: "/"}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
		p := suite.Pong{App: id, ID: id, Suite: 1, Version: e.Version, API: 1, Machine: machine, TS: time.Now().UnixMilli(), PID: os.Getpid(), Busy: []string{}}
		if busy && id == "multicam" {
			p.Busy = []string{"recording"}
		}
		json.NewEncoder(w).Encode(p)
	})
	if id == "piprompter" { // it watches the hardware for everyone
		for path, says := range map[string]m{
			"/battery": {"available": true, "percent": 82, "level": "", "minutes_left": 390},
			"/ups":     {"available": true, "battery": 100, "plugged": true, "low": false},
			"/net":     {"available": true, "connected": true, "hotspot": false, "band": "5", "signal": 88, "bars": 4, "level": ""},
		} {
			mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(says) })
		}
	}
	if id == "piprompter" {
		mux.HandleFunc("GET /scripts", func(w http.ResponseWriter, r *http.Request) {
			scripts := []m{}
			for _, name := range []string{"Intro", "Why I bought it", "Verdict"} {
				scripts = append(scripts, m{"title": name, "filename": name + ".md", "source": "saved"})
			}
			json.NewEncoder(w).Encode(m{"scripts": scripts})
		})
		mux.HandleFunc("POST /scripts/open", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "{}") })
	}
	if id == "multicam" {
		mux.HandleFunc("GET /api/lights", func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(m{"lights": []m{}, "looks": []m{{"id": "evening", "name": "Evening glow", "project": "Bike review"}, {"id": "day", "name": "Daylight", "project": ""}}})
		})
		mux.HandleFunc("GET /api/scenes", func(w http.ResponseWriter, r *http.Request) {
			scenes := []m{}
			for _, name := range []string{"At the desk", "Bike on the stand", "Close shots"} {
				scenes = append(scenes, m{"id": name, "name": name, "project": "Bike review", "live": "", "pictures": []string{}, "room": false, "saved": 1})
			}
			json.NewEncoder(w).Encode(m{"scenes": scenes, "order": nil})
		})
	}
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "<!doctype html><title>%s</title><body style='font:40px sans-serif;background:#0C0B14;color:#fff'><p>This is a stand-in for %s.", e.Name, e.Name)
	})
	go http.Serve(l, mux)
	done, err := suite.Register(studio, e, suite.Running{Port: port, PID: os.Getpid()})
	must(err)
	return done
}

// opened is what a launched stand-in does: it writes down how it was started.
func opened(args []string) {
	f, err := os.OpenFile(args[0], os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	must(err)
	defer f.Close()
	fmt.Fprintln(f, strings.Join(args[1:], " "))
	if len(args) == 4 && args[2] == "--sync" {
		time.Sleep(3 * time.Second)
		timeline(filepath.Join(args[3], "SYNCS"), filepath.Base(args[3]), 3000) // where it goes with no shoot.json
	}
}

// timeline writes one as AnySync does, with nothing on it.
func timeline(dir, name string, frames int) {
	must(os.MkdirAll(filepath.Join(dir, "XML"), 0o755))
	must(os.WriteFile(filepath.Join(dir, "XML", name+".xml"), []byte(fmt.Sprintf(`<xmeml version="4"><project><children><sequence id="sequence-1"><name>%s</name><duration>%d</duration><rate><timebase>25</timebase><ntsc>FALSE</ntsc></rate><media><video><track/></video></media></sequence></children></project></xmeml>`, name, frames)), 0o644))
}

func film(dir string) {
	at := time.Date(2026, 12, 23, 17, 33, 14, 0, time.UTC).UnixMilli()
	stamp := func(ts int64) m { return m{"at": time.UnixMilli(ts).UTC().Format(time.RFC3339), "ts": ts} }
	cams := []m{{"id": "a1", "name": "Wide"}, {"id": "b2", "name": "Close"}, {"id": "c3", "name": "Top"}}
	devices := []m{}
	for _, c := range cams {
		devices = append(devices, m{"id": c["id"], "kind": "camera", "name": c["name"], "folder": "Footage/" + c["name"].(string)})
	}
	devices = append(devices, m{"id": "mic", "kind": "recorder", "name": "Prompter mic", "folder": "Audio"})
	takes := []m{}
	for i, mins := range []int64{7, 6, 8} {
		id := fmt.Sprintf("20261223-17%02d", 33+i*12)
		start := at + int64(i)*12*60000
		end := start + mins*60000
		events := []m{}
		for k, ts := 0, start; ts < end; k, ts = k+1, ts+int64(55+k%3*30)*1000 {
			events = append(events, m{"kind": "switch", "camera_id": cams[(k+i)%3]["id"], "ts": ts})
		}
		log := "Misc/Session/takes/" + id + ".json"
		must(suite.WriteJSON(filepath.Join(dir, filepath.FromSlash(log)), m{"format": "take", "version": 1, "id": id, "started": stamp(start), "ended": stamp(end), "cameras": cams, "events": events}))
		takes = append(takes, m{"id": id, "log": log})
	}
	must(suite.WriteJSON(filepath.Join(dir, "shoot.json"), m{"format": "shoot", "version": 1, "id": "5f0c1b7e-2f0a-4a53-9a51-0a9f6f1f8f11", "name": "Camera bag review",
		"started": stamp(at), "fps": 25, "made_by": m{"app": "piprompter", "version": "1.1.0"}, "devices": devices, "takes": takes}))
}

// days films a bike review over a week: some parts have names that give them away, and some don't.
func days(folder, machine string) {
	now := time.Now()
	for i, d := range []struct {
		name  string
		ago   int
		hour  int
		takes int
		scene string
	}{{"Intro", 5, 10, 2, "ready"}, {"The bike", 5, 11, 3, "ready"}, {"Untitled", 2, 14, 4, "ready"}, {"Untitled", 1, 18, 1, "check"}, {"Verdict", 0, 0, 2, "working"}, {"Holiday", 60, 12, 3, "ready"}} {
		at := time.Date(now.Year(), now.Month(), now.Day()-d.ago, d.hour, 12, 0, 0, time.Local)
		if d.ago == 0 {
			at = now.Add(-10 * time.Minute)
		}
		dir := filepath.Join(folder, fmt.Sprintf("%s %s", at.Format("2006-01-02 1504"), d.name))
		take := func(k int) (string, int64) { return fmt.Sprintf("%d-%d", i, k), at.UnixMilli() + int64(k)*150000 }
		takes := []m{}
		for k := range d.takes {
			id, start := take(k)
			log := "Misc/Session/takes/" + id + ".json"
			must(suite.WriteJSON(filepath.Join(dir, filepath.FromSlash(log)), m{"format": "take", "version": 1, "id": id, "started": m{"ts": start}, "ended": m{"ts": start + 120000}, "cameras": []m{{"id": "a", "name": "Wide"}}, "events": []m{}}))
			takes = append(takes, m{"id": id, "log": log})
		}
		must(suite.WriteJSON(filepath.Join(dir, "shoot.json"), m{"format": "shoot", "version": 1, "id": fmt.Sprintf("days-%d", i), "name": d.name, "started": m{"ts": at.UnixMilli()},
			"devices": []m{{"id": "a", "kind": "camera", "name": "Wide"}, {"id": "b", "kind": "camera", "name": "Close"}}, "takes": takes}))
		if d.scene != "working" { // its timeline comes at the end
			timeline(dir, d.name+" synced", d.takes*120*25)
		}
		jobs(dir, machine, d.scene, 0.4)
	}
	// clips copied in by hand, from a camera no app knows about
	clips, at := filepath.Join(folder, "Helmet camera", "DCIM"), now.AddDate(0, 0, -30)
	must(os.MkdirAll(clips, 0o755))
	for _, name := range []string{"DJI_0001.MP4", "DJI_0002.MP4"} {
		must(os.WriteFile(filepath.Join(clips, name), nil, 0o644))
		must(os.Chtimes(filepath.Join(clips, name), at, at))
	}
	must(os.Chtimes(clips, at, at))
	must(os.Chtimes(filepath.Dir(clips), at, at))
}

func jobs(dir, machine, scene string, progress float64) {
	if scene == "filmed" {
		return
	}
	if scene == "moving" {
		scene, progress = "working", 0
	}
	names := [][2]string{{"ingest", "piprompter"}, {"clean", "piprompter"}, {"enhance", "piprompter"}, {"conform", "piprompter"}, {"sync", "anysync"}, {"deliver", "piprompter"}}
	at := map[string]int{"queued": 0, "start": 0, "upload": 5, "stopped": 0, "ready": 6, "check": 6}
	now, ok := at[scene]
	if !ok {
		now = 4
	}
	steps := []m{}
	for i, n := range names {
		s := m{"step": n[0], "app": n[1], "state": "waiting"}
		if i < now {
			s["state"] = "done"
		} else if i == now && scene == "stopped" {
			s["state"] = "failed"
		} else if scene == "stopped" {
			s["state"] = "skipped"
		} else if i == now && (scene == "start" || scene == "upload") {
			s["held"] = true
		} else if i == now && scene != "queued" {
			s["state"], s["progress"] = "running", progress
		}
		steps = append(steps, s)
	}
	updated := time.Now().UnixMilli()
	notes := []string{}
	switch scene {
	case "cutoff":
		updated -= 3600 * 1000
	case "check":
		notes = []string{"C0043.MP4 could not be read and was left out", "Close has no sound in take 3, so it was placed by its clock"}
	case "stopped":
		notes = []string{"This shoot needs 212 GB and there is 140 GB free. The cards haven't been changed."}
	}
	if scene == "ready" || scene == "check" || scene == "upload" {
		must(os.MkdirAll(filepath.Join(dir, "Premiere"), 0o755))
		must(os.WriteFile(filepath.Join(dir, "Premiere", "Camera bag review.prproj"), nil, 0o644))
	}
	must(suite.WriteJSON(filepath.Join(dir, "jobs.json"), m{"format": "jobs", "version": 1, "machine": machine, "run_by": m{"app": "piprompter", "machine": machine, "pid": os.Getpid(), "start": "standin"}, "updated": updated, "steps": steps, "notes": notes}))
}
