package hub

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Claude's app asks which tools there are when it starts, and goes by that list until it is closed. After an update of Studio
// it knew nothing of the new ones, and said that they weren't there. So one tool runs any of them by name, and studio_status
// says which there are now.

const (
	anyTool   = "use_tool"
	toolsFile = "ai-tools.json" // when each tool was first here
	newFor    = 7 * 24 * time.Hour
)

// newTools is what came with an update in the last days, by name, with what each does. The names alone among a hundred
// others told an AI nothing. A Studio that never wrote them down before calls none of them new.
func (h *Hub) newTools(now time.Time) map[string]string {
	h.toolsMu.Lock()
	defer h.toolsMu.Unlock()
	path := filepath.Join(h.Dir, toolsFile)
	var since map[string]int64
	if data, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(data, &since) != nil {
			since = nil
		}
	} else if !os.IsNotExist(err) {
		return nil
	}
	first, changed, fresh := since == nil, false, map[string]string{}
	if first {
		since = map[string]int64{}
	}
	for _, t := range h.tools(connect.AI{Can: connect.All}) {
		at, known := since[t.Name]
		if !known {
			if !first {
				at = now.UnixMilli()
			}
			since[t.Name], changed = at, true
		}
		if now.Sub(time.UnixMilli(at)) < newFor {
			fresh[t.Name] = t.Title
		}
	}
	if changed {
		if err := suite.WriteJSON(path, since); err != nil {
			log.Printf("connector: %v", err)
		}
	}
	return fresh
}

// shown is every tool an AI gets.
func (h *Hub) shown(who connect.AI) []mcp.Tool {
	list := h.onEither(who, h.counted(who, h.tools(who)))
	find := func(name string) (mcp.Tool, bool) {
		i := slices.IndexFunc(list, func(t mcp.Tool) bool { return t.Name == name })
		if i < 0 {
			return mcp.Tool{}, false
		}
		return list[i], true
	}
	names := []string{}
	fresh := h.newTools(time.Now())
	for i, t := range list {
		names = append(names, t.Name)
		if t.Name == "studio_status" {
			list[i].Do = func(ctx context.Context, args json.RawMessage) (any, error) {
				said, err := t.Do(ctx, args)
				if o, ok := said.(object); ok && err == nil {
					o[howKey] = h.howTo()
					came := object{}
					for name, title := range fresh {
						if _, may := find(name); may {
							came[name] = title
						}
					}
					if len(came) > 0 {
						o["new_tools"], o["new_tools_note"] = came, "These came with an update in the last week. If one isn't in your own list, it is still there: use_tool runs it."
					}
					o["tools"], o["tools_note"] = names, "Every tool there is now. Your own list may be from before an update of Studio. For one that isn't in it, or that takes something yours doesn't know of, use use_tool: with explain first, then to run it. If use_tool isn't in your list either, tell the person to quit the Claude app completely and open it again, or in a browser to refresh Studio's tools in Settings, Connectors."
				}
				return said, err
			}
		}
	}
	for i, t := range list {
		list[i].Do = func(ctx context.Context, args json.RawMessage) (any, error) {
			said, err := t.Do(ctx, args)
			if err == nil {
				said = h.tellHow(who, said)
			}
			return said, err
		}
	}
	return append(list, mcp.Tool{Name: anyTool, Title: "Use any tool of Studio", Required: []string{"tool"}, Risky: true,
		Description: "Run one of Studio's tools by its name. For a tool that isn't in your list, or has changed since: your list may be from before an update of Studio, and studio_status names every tool there is now. Never tell the person that a tool is missing before you have tried it here. The same rules hold as for the tool itself.",
		Input: object{"tool": text("Its name, such as play_recording"), "arguments": object{"type": "object", "description": "What to give it, as it asks for it. Its machine goes in here too"},
			"explain": yesNo("true: don't run it, only say what it does and what it takes")},
		Do: withArgs(func(ctx context.Context, args struct {
			Tool    string          `json:"tool"`
			Args    json.RawMessage `json:"arguments"`
			Explain bool            `json:"explain"`
		}) (any, error) {
			t, ok := find(args.Tool)
			if !ok {
				return nil, mcp.Refusal("There's no tool with that name that you may use. studio_status names all of them.")
			}
			if args.Explain {
				return t.Describe(), nil
			}
			if len(args.Args) == 0 || string(args.Args) == "null" {
				args.Args = json.RawMessage("{}")
			}
			return t.Do(ctx, args.Args)
		})})
}
