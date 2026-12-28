package interview

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"io/fs"
	"log"
	"math/big"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Door is the guest's way in: a server of its own, open only while there is an
// interview, with the two ends of the call and nothing else of Studio behind it.
// The host's end is for a device that isn't this machine, and has a key of its own. A
// browser only lets a page use the camera over https, so it has a certificate.
// Nobody vouches for that one, as nobody can for an address at home, so the
// guest's browser asks first whether to go on.
type Door struct {
	Room   *Room
	Files  fs.FS // the page's own files
	Nearby func(*http.Request) bool
	Host   map[string]func(*http.Request) (any, error) // what else the host's end asks for, by method and path
	Camera http.HandlerFunc                            // the host's cameras in Multicam, by {id}
	Still  http.HandlerFunc                            // one picture of such a camera
	Find   func(*http.Request) (any, error)            // what the two browsers find each other by
}

// Away is the way in for a guest who is somewhere else, by that way. It has the guest's side only,
// and takes no recordings: those go straight across to the call screen, which hands them on.
func (d *Door) Away(by Way) http.Handler {
	far := &Door{Room: d.Room, Files: d.Files, Find: d.Find, Nearby: func(*http.Request) bool { return d.Room.Comes() == by }}
	mux := http.NewServeMux()
	far.guest(mux, true)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		plain(w)
		mux.ServeHTTP(w, r)
	})
}

// What the pages are made of, by the name it has there.
var guestFiles = map[string]string{
	"guest.js": "text/javascript", "interview-call.js": "text/javascript", "interview-across.js": "text/javascript", "interview-record.js": "text/javascript",
	"interview-far.js": "text/javascript", "vdoninja-sdk.min.js": "text/javascript",
	"interview.html": "text/html; charset=utf-8", "interview-screen.js": "text/javascript", "page.js": "text/javascript", "interview-screen.css": "text/css",
	"guest.css": "text/css", "theme.css": "text/css", "icon.svg": "image/svg+xml", "fonts/inter.woff2": "font/woff2", "fonts/jost.woff2": "font/woff2",
}

const guestCSP = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self'; font-src 'self'; media-src 'self' blob:; connect-src 'self' wss://wss.vdo.ninja https://turnservers.vdo.ninja; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

const tokenHeader, hostHeader = "X-Guest", "X-Host"

func (d *Door) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	plain(w)
	d.routes().ServeHTTP(w, r)
}

func plain(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", guestCSP)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Robots-Tag", "noindex")
}

func (d *Door) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /studio/{name...}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		kind, ok := guestFiles[name]
		if !ok || !d.Nearby(r) {
			http.NotFound(w, r)
			return
		}
		d.file(w, name, kind)
	})
	d.guest(mux, false)
	for _, list := range []map[string]func(*http.Request) (any, error){d.Room.PageRoutes(HostSide), d.Host} {
		for path, do := range list {
			method, rest, _ := strings.Cut(path, " ")
			mux.HandleFunc(method+" /host"+rest, d.answer(func(r *http.Request) bool { return d.Room.Hosts(r.Header.Get(hostHeader)) }, do))
		}
	}
	for what, show := range map[string]http.HandlerFunc{"camera": d.Camera, "still": d.Still} {
		mux.HandleFunc("GET /host/"+what+"/{id}", func(w http.ResponseWriter, r *http.Request) { // a picture can't bring a header
			if show == nil || !d.Nearby(r) || !d.Room.Hosts(r.URL.Query().Get("key")) {
				http.NotFound(w, r)
				return
			}
			show(w, r)
		})
	}
	return mux
}

// guest is the guest's side. From away the page's own files are under its link too, as the meeting point only knows that.
func (d *Door) guest(mux *http.ServeMux, away bool) {
	mux.HandleFunc("GET /i/{key}/studio/{name...}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		kind, ok := guestFiles[name]
		if !ok || !away || !d.Nearby(r) || !d.Room.Knows(r.PathValue("key")) {
			http.NotFound(w, r)
			return
		}
		d.file(w, name, kind)
	})
	mux.HandleFunc("GET /i/{key}", func(w http.ResponseWriter, r *http.Request) {
		if !d.Nearby(r) {
			http.NotFound(w, r)
			return
		}
		if away {
			d.page(w, r.PathValue("key"))
			return
		}
		d.file(w, "guest.html", "text/html; charset=utf-8") // it says so itself if the link has stopped working
	})
	mux.HandleFunc("GET /i/{key}/welcome", d.ask(false, func(r *http.Request) (any, error) {
		return d.Room.Welcome(r.PathValue("key"), r.Header.Get(tokenHeader))
	}))
	mux.HandleFunc("POST /i/{key}/join", d.ask(false, func(r *http.Request) (any, error) {
		var a struct {
			Name       string `json:"name"`
			Agreed     bool   `json:"agreed"`
			Headphones bool   `json:"headphones"`
		}
		if err := Body(r, &a); err != nil {
			return nil, err
		}
		token, err := d.Room.Join(r.PathValue("key"), a.Name, a.Agreed, a.Headphones)
		return map[string]string{"token": token}, err
	}))
	mux.HandleFunc("POST /i/{key}/stop", d.ask(true, func(r *http.Request) (any, error) { return struct{}{}, d.Room.StopMine() }))
	if d.Find != nil {
		mux.HandleFunc("GET /i/{key}/find", d.ask(true, d.Find))
	}
	for path, do := range d.Room.PageRoutes(GuestSide) {
		if away && path == addPiece {
			continue
		}
		method, rest, _ := strings.Cut(path, " ")
		mux.HandleFunc(method+" /i/{key}"+rest, d.ask(true, do))
	}
}

func (d *Door) page(w http.ResponseWriter, key string) {
	data, err := fs.ReadFile(d.Files, "guest.html")
	if err != nil || !d.Room.Knows(key) {
		http.Error(w, "This link has finished. Ask the person who sent it for a new one.", http.StatusGone)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(bytes.ReplaceAll(data, []byte(`"/studio/`), []byte(`"/i/`+key+`/studio/`)))
}

func (d *Door) file(w http.ResponseWriter, name, kind string) {
	data, err := fs.ReadFile(d.Files, name)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(data)
}

// ask answers one of the page's questions. Past the first two, only the browser that joined gets an answer.
func (d *Door) ask(joined bool, do func(*http.Request) (any, error)) http.HandlerFunc {
	return d.answer(func(r *http.Request) bool {
		return !joined || d.Room.Mine(r.PathValue("key"), r.Header.Get(tokenHeader))
	}, do)
}

func (d *Door) answer(may func(*http.Request) bool, do func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var v any
		err := error(ErrNotYours)
		status := http.StatusForbidden
		if d.Nearby(r) && ownPage(r) && may(r) {
			v, err = do(r)
			status = http.StatusConflict
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if err != nil {
			var p Problem
			if !errors.As(err, &p) {
				log.Print(err)
				p, status = "Something went wrong. It will be tried again.", http.StatusInternalServerError
			} else if p == ErrNone {
				status = http.StatusGone
			}
			w.WriteHeader(status)
			v = map[string]string{"error": string(p)}
		}
		json.NewEncoder(w).Encode(v)
	}
}

func ownPage(r *http.Request) bool {
	if r.Method == http.MethodGet {
		return true
	}
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" || kind != "application/json" && kind != "application/octet-stream" {
		return false
	}
	origin := r.Header.Get("Origin")
	u, err := url.Parse(origin)
	return origin == "" || err == nil && u.Host == r.Host
}

func Body(r *http.Request, v any) error {
	if json.NewDecoder(io.LimitReader(r.Body, 2*maxLetter)).Decode(v) != nil {
		return Problem("That wasn’t understood.")
	}
	return nil
}

const addPiece = "POST /pieces/{id}/{n}"

// PageRoutes are what either end of the call asks for, by method and path.
func (r *Room) PageRoutes(s Side) map[string]func(*http.Request) (any, error) {
	number := func(q *http.Request, name string) int {
		n, err := strconv.Atoi(q.URL.Query().Get(name))
		if err != nil {
			return -1
		}
		return n
	}
	add := func(from Side) func(*http.Request) (any, error) {
		return func(q *http.Request) (any, error) {
			n, err := strconv.Atoi(q.PathValue("n"))
			if err != nil || n < 0 {
				return nil, Problem("That wasn’t understood.")
			}
			data, err := io.ReadAll(io.LimitReader(q.Body, MaxPiece+1))
			if err != nil || len(data) > MaxPiece {
				return nil, Problem("That piece didn’t arrive whole.")
			}
			a := q.URL.Query()
			return r.Add(from, q.PathValue("id"), n, number(q, "made"), a.Get("type"), a.Get("sum"), data)
		}
	}
	list := map[string]func(*http.Request) (any, error){
		"POST /sit": func(q *http.Request) (any, error) {
			var a struct {
				Page string `json:"page"`
			}
			if err := Body(q, &a); err != nil {
				return nil, err
			}
			return struct{}{}, r.Sit(s, a.Page)
		},
		"GET /news": func(q *http.Request) (any, error) {
			return r.Wait(q.Context(), s, q.URL.Query().Get("page"), number(q, "since"), number(q, "read"))
		},
		"POST /post": func(q *http.Request) (any, error) {
			var a struct {
				Page string          `json:"page"`
				To   string          `json:"to"`
				Data json.RawMessage `json:"data"`
			}
			if err := Body(q, &a); err != nil {
				return nil, err
			}
			return struct{}{}, r.Post(s, a.Page, a.To, a.Data)
		},
		"POST /health": func(q *http.Request) (any, error) {
			var a Health
			if err := Body(q, &a); err != nil {
				return nil, err
			}
			return struct{}{}, r.Fare(s, a)
		},
		"GET /pieces/{id}": func(q *http.Request) (any, error) { return r.Got(s, q.PathValue("id")) },
		addPiece:           add(s),
		"POST /pieces/{id}/end": func(q *http.Request) (any, error) {
			var a struct {
				Of  int  `json:"of"`
				Cut bool `json:"cut"`
			}
			if err := Body(q, &a); err != nil {
				return nil, err
			}
			return r.End(s, q.PathValue("id"), a.Of, a.Cut)
		},
	}
	if s == HostSide { // the call screen hands on what a guest from away sent it
		list["POST /passed/{id}/{n}"] = add(GuestSide)
	}
	return list
}

// Certificate is this machine's own, kept so that a guest is asked about it
// once, and made again when it is old or the machine has another address.
func Certificate(dir string, names []string, now time.Time) (tls.Certificate, error) {
	path := filepath.Join(dir, "door.pem")
	if data, err := os.ReadFile(path); err == nil {
		if c, err := tls.X509KeyPair(data, data); err == nil {
			if leaf, err := x509.ParseCertificate(c.Certificate[0]); err == nil && now.Before(leaf.NotAfter.AddDate(0, 0, -7)) && now.After(leaf.NotBefore) &&
				!slices.ContainsFunc(names, func(n string) bool { return leaf.VerifyHostname(n) != nil }) {
				return c, nil
			}
		}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return tls.Certificate{}, err
	}
	about := x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "GORILLAGEAR Studio at home"},
		NotBefore: now.Add(-24 * time.Hour), NotAfter: now.AddDate(0, 0, 390),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true}
	for _, n := range names {
		if ip := net.ParseIP(n); ip != nil {
			about.IPAddresses = append(about.IPAddresses, ip)
		} else {
			about.DNSNames = append(about.DNSNames, n)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, &about, &about, key.Public(), key)
	if err != nil {
		return tls.Certificate{}, err
	}
	secret, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return tls.Certificate{}, err
	}
	data := append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: secret})...)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return tls.Certificate{}, err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(data, data)
}
