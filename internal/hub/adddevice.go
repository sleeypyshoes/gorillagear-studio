package hub

import (
	"context"
	"net"
	"net/http"
	"strconv"

	"github.com/sleeypyshoes/gorillagear-studio/internal/interview"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// AddDevice is what someone needs to bring in another phone, tablet or computer: "Add a device" shows it, in large figures.
type AddDevice struct {
	Machine Machine `json:"machine"`
	Here    bool    `json:"here"` // the page is on this machine, so what is missing can be put right there
	Open    bool    `json:"open"` // other devices can come in at all
	Asks    bool    `json:"asks"` // for a PIN
	Chosen  bool    `json:"chosen"`
	Broken  bool    `json:"broken"`
	PIN     string  `json:"pin,omitempty"`
	Address string  `json:"address,omitempty"`
	Name    string  `json:"name"` // the same by name, which some phones can't find
	QR      string  `json:"qr,omitempty"`
	QRSize  int     `json:"qr_size,omitempty"`
}

// addDevice shows the PIN to this machine and to devices that signed in with it themselves, and only on its own network. The code to
// scan is the address alone, so a photo of it lets nobody in.
func (h *Hub) addDevice(r *http.Request) (AddDevice, error) {
	port := strconv.Itoa(h.Port())
	st := AddDevice{Machine: Machine{h.Machine, h.Kind, h.form()}, Here: isLocal(r), Open: h.openToNetwork(h.snapshot()), Name: h.Machine + ".local:" + port}
	if !h.nearby(r) {
		return st, problem(http.StatusForbidden, "A device can only be added on this machine's own network.")
	}
	st.Asks, st.Chosen = suite.PINRequired(h.Dir)
	if host := h.homeAddress(); host != "" && st.Open {
		st.Address = net.JoinHostPort(host, port)
		st.QR, st.QRSize, _ = interview.QR("http://" + st.Address + "/")
	}
	if st.Asks {
		if err := h.signedIn(r); err != nil {
			return st, err
		}
		pin, err := suite.PIN(h.Dir)
		_, listErr := suite.Devices(h.Dir)
		if st.Broken = err != nil || listErr != nil; !st.Broken {
			st.PIN = pin
		}
	}
	return st, nil
}

// addToOther is the same for the linked machine. This one is signed in there, so it is only for those who are signed in here: with the
// PIN off, anyone on the network may use this machine, and would be told the other's.
func (h *Hub) addToOther(r *http.Request) (AddDevice, error) {
	if err := h.signedIn(r); err != nil {
		return AddDevice{}, problem(http.StatusForbidden, "The other machine's PIN is shown on that machine, and here on the machine itself.")
	}
	if !h.nearby(r) {
		return AddDevice{}, problem(http.StatusForbidden, "A device can only be added on this machine's own network.")
	}
	ctx, cancel := context.WithTimeout(r.Context(), linkTimeout)
	defer cancel()
	var st AddDevice
	err := h.other(ctx, "GET", "/api/add-device", nil, &st)
	st.Here = false
	return st, err
}

func (h *Hub) addDeviceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/add-device", func(w http.ResponseWriter, r *http.Request) {
		show := h.addDevice
		if r.URL.Query().Get("machine") == "other" {
			show = h.addToOther
		}
		v, err := show(r)
		answer(w, v, err)
	})
}
