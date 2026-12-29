package hub

import (
	"cmp"
	"context"
	"crypto/rand"
	"log"
	"net/http"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// What a machine is called. Its own name, Hub.Machine, is the one the network knows it by and stays as it is: addresses, shoots and links
// go by it. A person can give it another to see and to say, such as "Desktop". That one is kept on the machine itself, so that every
// device and every AI has the same one. Its id stays too, whatever happens to either.

// name is what this machine is called.
func (h *Hub) name() string { return cmp.Or(h.snapshot().Called, h.Machine) }

// isMe says whether somebody means this machine.
func (h *Hub) isMe(said string) bool {
	return sameMachine(said, h.Machine) || sameMachine(said, h.name())
}

func (h *Hub) thisMachine() Machine {
	return Machine{Name: h.Machine, Kind: h.Kind, Form: h.form(), Called: h.snapshot().Called, ID: h.machineID()}
}

// shownAs is what the machine that calls itself this is called, as a shoot has it.
func (h *Hub) shownAs(own string) string {
	if own != "" && sameMachine(own, h.Machine) {
		return h.name()
	}
	for _, f := range h.fars() {
		if own != "" && f.id == "other" && sameMachine(own, f.own) {
			return f.name
		}
	}
	return own
}

// machineID is this machine's own for good. Two iPads are both called "ipad", and a name can be changed.
func (h *Hub) machineID() string {
	if id := h.snapshot().ID; id != "" {
		return id
	}
	if err := h.changeSettings(func(s *Settings) { s.ID = cmp.Or(s.ID, strings.ToLower(rand.Text())) }); err != nil {
		log.Print(err)
	}
	return h.snapshot().ID
}

// chosenName tidies a name that another machine says it was given. It is only shown.
func chosenName(name string) string {
	if strings.TrimSpace(name) == "" {
		return ""
	}
	name, _ = called(strings.ReplaceAll(name, "|", "/"), "", "") // an undo has the name before a |
	return name
}

// nameMachine gives this machine or a connected one another name. With none it goes by its own again.
func (h *Hub) nameMachine(ctx context.Context, id, name string) error {
	name = chosenName(name)
	taken := func(by string) error {
		return problem(http.StatusConflict, "%s is called that already. Two of one name are hard to tell apart.", by)
	}
	if name != "" {
		if id != "this" && h.isMe(name) {
			return taken(h.name())
		}
		for _, f := range h.fars() {
			if f.id != id && (sameMachine(name, f.name) || sameMachine(name, f.own)) {
				return taken(f.name)
			}
		}
	}
	if id == "this" {
		if sameMachine(name, h.Machine) {
			name = ""
		}
		return h.changeSettings(func(s *Settings) { s.Called = name })
	}
	base, token, err := h.machineAt(id)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, linkTimeout)
	defer cancel()
	if err := askStudio(ctx, base, token, "POST", "/api/machines/this/name", map[string]string{"name": name}, &struct{}{}); err != nil {
		if p, e := suite.Ping(ctx, base); e == nil && p.MachineID == "" {
			return problem(http.StatusConflict, "Studio there is %s, which can't be given a name yet. Update it first.", p.Version)
		}
		return err
	}
	h.calledNow(id, name)
	return nil
}

// calledNow keeps what a connected machine is called, for when it doesn't answer.
func (h *Hub) calledNow(id, name string) {
	name = chosenName(name)
	s := h.snapshot()
	same := id == "other" && s.LinkCalled == name
	for _, b := range s.Beside {
		same = same || b.ID == id && b.Called == name
	}
	if same {
		return
	}
	if err := h.changeSettings(func(s *Settings) {
		if id == "other" {
			s.LinkCalled = name
		}
		for i := range s.Beside {
			if s.Beside[i].ID == id {
				s.Beside[i].Called = name
			}
		}
	}); err != nil {
		log.Print(err)
	}
}

func (h *Hub) nameRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/machines/{id}/name", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Name string `json:"name"`
		}
		err := body(r, &ask)
		if err == nil && !h.mayLetIn(r) {
			err = problem(http.StatusForbidden, "Do that on the machine itself, or on a device that's already in.")
		}
		if err == nil {
			err = h.nameMachine(r.Context(), r.PathValue("id"), ask.Name)
		}
		answer(w, struct{}{}, err)
	})
}
