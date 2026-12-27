package hub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func pinIn(t *testing.T, h *Hub, pin string) string {
	t.Helper()
	r := httptest.NewRequest("POST", "http://192.168.1.5:8070/api/login", strings.NewReader(`{"pin":"`+pin+`"}`))
	r.RemoteAddr = phone
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.server.Handler.ServeHTTP(w, r)
	c := w.Result().Cookies()
	if len(c) != 1 {
		t.Fatalf("not signed in: %d %s", w.Code, w.Body)
	}
	return c[0].Name + "=" + c[0].Value
}

// The PIN is for this machine and for who came in with it, on its own network, and never in the code to scan.
func TestAddingADevice(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	suite.SetPIN(h.Dir, "0427")
	suite.RequirePIN(h.Dir, true)
	cookie := pinIn(t, h, "0427")
	look := func(from string, headers ...string) (int, AddDevice, string) {
		code, text := ask(h, from, "GET", "/api/add-device", "", headers...)
		var d AddDevice
		json.Unmarshal([]byte(text), &d)
		return code, d, text
	}
	if code, d, text := look(here); code != 200 || d.PIN != "0427" || !d.Here || !d.Asks || !d.Open {
		t.Errorf("here: %d %s", code, text)
	} else if strings.Contains(d.Address, "0427") || d.Address != "" && d.QR == "" {
		t.Errorf("the address and its code: %q", d.Address)
	}
	if code, d, text := look(phone, "Cookie", cookie); code != 200 || d.PIN != "0427" || d.Here {
		t.Errorf("a device that's in: %d %s", code, text)
	}
	for who, headers := range map[string][]string{"not in": nil, "a wrong one": {"Cookie", "gg_device=wrong"}} {
		if code, _, text := look(phone, headers...); code != 401 || strings.Contains(text, "0427") {
			t.Errorf("%s: %d %s", who, code, text)
		}
	}
	// a tunnel on this machine, such as Tailscale's to the internet, and an address from outside, even signed in
	for _, from := range []string{here, phone} {
		if code, _, text := look(from, "Cookie", cookie, "X-Forwarded-For", "203.0.113.9"); code == 200 || strings.Contains(text, "0427") {
			t.Errorf("passed on from %s: %d %s", from, code, text)
		}
	}
	if code, _, text := look("203.0.113.9:1", "Cookie", cookie); code == 200 || strings.Contains(text, "0427") {
		t.Errorf("from the internet: %d %s", code, text)
	}

	// off: anyone near may look, and there is no PIN to tell, though one is kept
	suite.RequirePIN(h.Dir, false)
	if code, d, text := look(phone); code != http.StatusOK || d.Asks || strings.Contains(text, "0427") {
		t.Errorf("with the PIN off: %d %s", code, text)
	}
	// and this machine's open door is no way to the linked one's PIN
	if code, text := ask(h, phone, "GET", "/api/add-device?machine=other", ""); code != 403 {
		t.Errorf("the other machine's: %d %s", code, text)
	}
}
