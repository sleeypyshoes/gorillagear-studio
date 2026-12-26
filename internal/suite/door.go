package suite

import (
	"crypto/subtle"
	"net"
	"net/http"
	"os"
)

// On a computer, whatever runs on the machine itself is trusted. On a phone every other app would be too, so there
// the phone app makes a key, and gives it to its own programs (in DoorKey) and its own pages (in a cookie). Without
// it, nothing on the phone gets further than the ping. On a computer there is none, and nothing changes.
const (
	DoorKey    = "GORILLAGEAR_DOOR_KEY"
	doorHeader = "X-Gorillagear-Door"
	doorCookie = "gg_door"
)

// DoorOpen says whether a request may come in as far as that key goes. Other devices don't need it: they have the PIN.
func DoorOpen(r *http.Request) bool {
	key := os.Getenv(DoorKey)
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip := net.ParseIP(host); key == "" || r.URL.Path == "/api/ping" || ip != nil && !ip.IsLoopback() {
		return true
	}
	given := r.Header.Get(doorHeader)
	if c, err := r.Cookie(doorCookie); given == "" && err == nil {
		given = c.Value
	}
	return subtle.ConstantTimeCompare([]byte(given), []byte(key)) == 1
}

// withKey shows the key to the other apps on this machine, and to nobody else.
type withKey struct{ next http.RoundTripper }

func (t withKey) RoundTrip(r *http.Request) (*http.Response, error) {
	if key := os.Getenv(DoorKey); key != "" {
		if ip := net.ParseIP(r.URL.Hostname()); ip != nil && ip.IsLoopback() {
			r = r.Clone(r.Context())
			r.Header.Set(doorHeader, key)
		}
	}
	return t.next.RoundTrip(r)
}
