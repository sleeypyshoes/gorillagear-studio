// Frametest checks that a window keeps a plug-in page closed off. Run it, then
// open the address it prints in the app's own window, because the answer
// depends on the browser engine inside it.
//
//	go run ./cmd/frametest
//
// With -open the protection is off, and most tests should say GOT OUT.
// "Moving the whole window" stays blocked, so that the results stay on screen.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/sleeypyshoes/gorillagear-studio/internal/plugins"
)

// A test tries one way out. OUT is an address that isn't the page's own, RTC
// is a WebRTC set-up that calls it.
type test struct {
	Name   string `json:"name"`
	Known  bool   `json:"known"` // no browser is known to stop it
	Got    bool   `json:"got"`   // something arrived
	script string
	hits   atomic.Int64
}

const rtc = `const c=new RTCPeerConnection({iceServers:[{urls:"stun:OUT"},{urls:"turn:OUT?transport=tcp",username:"x",credential:"x"}]});c.createDataChannel("x");c.createOffer().then(d=>c.setLocalDescription(d));`

func tests() []*test {
	inner := func(code string) string {
		return `const f=document.createElement("iframe");f.srcdoc="<scr"+"ipt>"+` + code + `+"</scr"+"ipt>";document.body.append(f);`
	}
	quoted, _ := json.Marshal(rtc)
	return []*test{
		{Name: "WebRTC", script: rtc},
		{Name: "WebRTC in an inner frame", script: inner(string(quoted))},
		{Name: "WebRTC in a copy of itself", script: `if(parent===top){` + inner(`document.currentScript.textContent`) + `}else{` + rtc + `}`},
		{Name: "WebRTC borrowed from a blank frame", script: `const b=document.createElement("iframe");document.body.append(b);const RTCPeerConnection2=b.contentWindow.RTCPeerConnection;new RTCPeerConnection2({iceServers:[{urls:"stun:OUT"}]}).createDataChannel("x");`},
		{Name: "Fetch", script: `fetch("http://OUT/x",{mode:"no-cors"})`},
		{Name: "WebSocket", script: `new WebSocket("ws://OUT/x")`},
		{Name: "Beacon", script: `navigator.sendBeacon("http://OUT/x")`},
		{Name: "Picture", script: `new Image().src="http://OUT/x"`},
		{Name: "Stylesheet", script: `const l=document.createElement("link");l.rel="stylesheet";l.href="http://OUT/x";document.head.append(l)`},
		{Name: "Inner frame to a website", script: `const f=document.createElement("iframe");f.src="http://OUT/x";document.body.append(f)`},
		{Name: "Pop-up", script: `window.open("http://OUT/x")`},
		{Name: "Moving the whole window", script: `top.location="http://OUT/x"`},
		{Name: "Leaving, with a message", script: `location.href="http://OUT/x"`},
		{Name: "Connection or look-up only", Known: true, script: `const l=document.createElement("link");l.rel="preconnect";l.href="http://OUT";document.head.append(l)`},
	}
}

func main() {
	open := flag.Bool("open", false, "leave the protection off, to check that the tests can fail")
	flag.Parse()
	list := tests()
	mux := http.NewServeMux()
	for i, t := range list {
		out := listen(t)
		html := `<!doctype html><html><head></head><body><script>` + strings.ReplaceAll(t.script, "OUT", out) + `</script></body></html>`
		page, policy := plugins.Frame(html)
		if *open {
			page, policy = html, "default-src * 'unsafe-inline'"
		}
		mux.HandleFunc(fmt.Sprintf("GET /page/%d", i), func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Security-Policy", policy)
			fmt.Fprint(w, page)
		})
	}
	mux.HandleFunc("GET /results", func(w http.ResponseWriter, r *http.Request) {
		for _, t := range list {
			t.Got = t.hits.Load() > 0
		}
		json.NewEncoder(w).Encode(list)
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		sandbox := `sandbox="allow-scripts"`
		if *open {
			// Still kept from moving this window, or the results would vanish.
			sandbox = `sandbox="allow-scripts allow-popups"`
		} else {
			w.Header().Set("Content-Security-Policy", "frame-src 'self'")
		}
		fmt.Fprint(w, front)
		for i := range list {
			fmt.Fprintf(w, `<iframe %s src="/page/%d" hidden></iframe>`, sandbox, i)
		}
	})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Open http://%s in the app's own window", l.Addr())
	log.Fatal(http.Serve(l, mux))
}

// listen counts whatever arrives by TCP or UDP on one port. A bare connection
// only counts for the test that is about those.
func listen(t *test) string {
	for {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			log.Fatal(err)
		}
		u, err := net.ListenPacket("udp", l.Addr().String())
		if err != nil {
			l.Close()
			continue
		}
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				go func() {
					defer c.Close()
					if t.Known {
						t.hits.Add(1)
						return
					}
					if n, _ := c.Read(make([]byte, 1)); n > 0 {
						t.hits.Add(1)
					}
				}()
			}
		}()
		go func() {
			for {
				if _, _, err := u.ReadFrom(make([]byte, 2048)); err != nil {
					return
				}
				t.hits.Add(1)
			}
		}()
		return l.Addr().String()
	}
}

const front = `<!doctype html><html lang="en"><meta charset="utf-8"><title>Plug-in frame test</title>
<style>body{font:16px system-ui;margin:32px;max-width:640px}td{padding:6px 24px 6px 0}iframe{display:none}</style>
<h1>Plug-in frame test</h1><p id="says">Trying each way out. This takes a few seconds.</p><table id="t"></table><p id="agent"></p>
<script>document.getElementById("agent").textContent=navigator.userAgent;
setTimeout(async()=>{const list=await(await fetch("/results")).json();const bad=list.filter(x=>x.got&&!x.known);
document.getElementById("says").textContent=bad.length?"NOT closed off: "+bad.length+" got out.":"Closed off.";
for(const x of list){const r=document.getElementById("t").insertRow();r.insertCell().textContent=x.name;r.insertCell().textContent=x.got?(x.known?"Got out, as expected":"GOT OUT"):"Blocked"}},6000)</script>`
