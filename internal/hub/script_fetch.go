package hub

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
)

// A project is shared with the linked machine, and so are its parts, which name their scripts. A script's words stay where they were
// written, though: a part made on the computer shows on the tablet with a script that isn't there. So a script that is asked for and
// isn't on this machine is fetched from the linked one first, under the same name, and never over one that is here. When it can't be,
// the person is told which machine has to be on.

// notHere says whether a saved script is missing from this machine. It says no when the prompter can't be asked.
func (h *Hub) notHere(ctx context.Context, filename, source string) bool {
	if filename == "" || source != "" && source != "saved" {
		return false
	}
	list, err := h.scripts(ctx)
	return err == nil && !slices.ContainsFunc(list, func(s listedScript) bool { return s.Filename == filename && s.Source == "saved" })
}

// fetchScript fetches a saved script from the linked machine, and says what it is called here.
func (h *Hub) fetchScript(ctx context.Context, filename string) (string, error) {
	isnt := "This script isn't on " + h.Machine
	if h.snapshot().Link == "" {
		return "", mcp.Refusal(isnt + ". It was deleted or renamed, or is on another machine. Choose another script.")
	}
	p, err := h.reach(ctx)
	if err != nil {
		there := h.linkedName()
		return "", mcp.Refusal(isnt + " yet, and " + there + " can't be reached to fetch it. Turn " + there + " on, with Studio open and on the same Wi-Fi, then try again.")
	}
	var given sentScript
	by := relayedAI{ID: "studio", Name: "Studio on " + h.Machine, Can: connect.Look}
	if err := h.sendTo(ctx, p, givePath, object{"filename": filename, "by": by}, &given); err != nil {
		var said mcp.Refusal
		if errors.As(err, &said) && strings.Contains(string(said), string(noSuchScript)) {
			return "", mcp.Refusal(isnt + " or on " + p.Machine + ". It was deleted or renamed. Choose another script.")
		}
		return "", mcp.Refusal(isnt + " yet, and it couldn't be fetched from " + p.Machine + ". Open Prompter on " + p.Machine + " and check that both have the same version of Studio, then try again.")
	}
	given.Filename, given.Replace = filename, false
	got, err := h.person().takeScript(ctx, given)
	if err != nil {
		return "", err
	}
	return got.Filename, nil
}

// openScript puts a script on the prompter. One that isn't on this machine is fetched from the linked one first.
func (h *Hub) openScript(ctx context.Context, s scriptArgs) error {
	err := h.app(ctx, thePrompter, "POST", "/scripts/open", s, nil)
	var said mcp.Refusal // anything else it says stands: somebody is reading, or it isn't open
	if err == nil || !errors.As(err, &said) || !strings.Contains(string(said), "No such script") || !h.notHere(ctx, s.Filename, s.Source) {
		return err
	}
	now, err := h.fetchScript(ctx, s.Filename)
	if err != nil {
		return err
	}
	return h.app(ctx, thePrompter, "POST", "/scripts/open", scriptArgs{now, "saved"}, nil)
}
