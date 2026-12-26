package suite

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestOtherAppsOnAPhoneStayOut(t *testing.T) {
	ask := func(from, path string, set func(*http.Request)) bool {
		r := httptest.NewRequest("GET", path, nil)
		r.RemoteAddr = from
		if set != nil {
			set(r)
		}
		return DoorOpen(r)
	}
	if !ask("127.0.0.1:5000", "/api/state", nil) {
		t.Error("a computer without the key asks for it")
	}
	t.Setenv(DoorKey, "right")
	for name, c := range map[string]struct {
		from, path string
		set        func(*http.Request)
		in         bool
	}{
		"another app":             {"127.0.0.1:5000", "/api/state", nil, false},
		"another app, IPv6":       {"[::1]:5000", "/api/state", nil, false},
		"another app, mapped":     {"[::ffff:127.0.0.1]:5000", "/", nil, false},
		"a wrong key":             {"127.0.0.1:5000", "/", func(r *http.Request) { r.Header.Set(doorHeader, "wrong") }, false},
		"the ping":                {"127.0.0.1:5000", "/api/ping", nil, true},
		"one of our programs":     {"127.0.0.1:5000", "/", func(r *http.Request) { r.Header.Set(doorHeader, "right") }, true},
		"our own page":            {"127.0.0.1:5000", "/", func(r *http.Request) { r.AddCookie(&http.Cookie{Name: doorCookie, Value: "right"}) }, true},
		"a device on the network": {"192.168.0.7:5000", "/", nil, true},
	} {
		if got := ask(c.from, c.path, c.set); got != c.in {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestStudioShowsItsKeyToAppsHere(t *testing.T) {
	t.Setenv(DoorKey, "right")
	var got string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r.Header.Get(doorHeader) }))
	defer s.Close()
	res, err := Client.Get(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if got != "right" {
		t.Errorf("an app here was shown %q", got)
	}
	away, _ := http.NewRequest("GET", "http://192.168.0.7/", nil)
	_, _ = withKey{seen(func(r *http.Request) { got = r.Header.Get(doorHeader) })}.RoundTrip(away)
	if got != "" {
		t.Error("another machine was shown the key")
	}
}

type seen func(*http.Request)

func (f seen) RoundTrip(r *http.Request) (*http.Response, error) {
	f(r)
	return nil, http.ErrAbortHandler
}

func TestThePhoneAppSaysWhatCameWithIt(t *testing.T) {
	at := t.TempDir()
	if err := os.WriteFile(filepath.Join(at, "multicam.json"), []byte(`{"id":"multicam","name":"Multicam","version":"1.0.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GORILLAGEAR_PARTS", at)
	if got := Held(); !slices.Equal(got, []string{"multicam"}) {
		t.Errorf("held: %v", got)
	}
}
