package hub

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
)

// Checking the subtitles AnySync makes: reading them, and putting words right.

const cuesAtOnce = 300

func (h *Hub) subtitles() shoots.Subtitles { return shoots.Subtitles{Dir: h.Dir} }

func (h *Hub) subtitleTools(who connect.AI) []mcp.Tool {
	list := []mcp.Tool{
		{Name: "list_subtitles", Title: "List subtitles", Reads: true,
			Description: "The subtitle files AnySync has made on this machine, newest first: the shoot, the timeline each one matches, and how good the engine that listened is. Quick gets a good few words wrong and has no punctuation; accurate and online get few wrong.",
			Do:          plainTool(h.toolSubtitles)},
		{Name: "read_subtitles", Title: "Read subtitles", Reads: true, Required: []string{"subtitles"},
			Description: "What a subtitle file says, by number. unsure lists words the engine doubted: look at those first, but it can be sure and wrong. If the shoot had a script, compare it with read_script, remembering that people don't always read it word for word. A long file comes in parts: pass next as from.",
			Input:       object{"subtitles": text("The id, from list_subtitles"), "from": object{"type": "integer", "minimum": 1, "description": "The number to begin at"}}, Do: withArgs(h.toolReadSubtitles)},
	}
	if !who.Does() {
		return list
	}
	line := object{"type": "object", "required": []string{"number", "text"}, "properties": object{"number": object{"type": "integer", "minimum": 1}, "text": text("All of what this subtitle should say")}}
	return append(list, mcp.Tool{Name: "correct_subtitles", Title: "Put subtitles right", Required: []string{"subtitles", "version", "lines"},
		Description: "Change the words of some subtitles: misheard words, names, capitals and punctuation. Write what was said, not what would read better. Times can't be changed, so keep each subtitle's words in it. The file as it was is kept beside it. Tell the person what you changed, and any you weren't sure of.",
		Input: object{"subtitles": text("The id, from list_subtitles"), "version": text("From read_subtitles, or from your last correction"),
			"lines": object{"type": "array", "minItems": 1, "maxItems": 1000, "items": line, "description": "Only the ones that change"}}, Do: withArgs(asker{h, who}.correctSubtitles)})
}

func (h *Hub) toolSubtitles(context.Context) (any, error) {
	out := []object{}
	for _, s := range h.subtitles().All() {
		out = append(out, object{"id": s.ID, "shoot": s.Name, "timeline": s.Timeline, "file": filepath.Base(s.File), "made": s.Made.Format(time.RFC3339), "engine": s.Engine, "corrected": s.Corrected})
		if len(out) == 50 {
			break
		}
	}
	v := object{"subtitles": out}
	if len(out) == 0 {
		v["note"] = "None yet. The person makes them in AnySync: Export, More options, Subtitles."
	}
	return v, nil
}

func (h *Hub) toolReadSubtitles(_ context.Context, a struct {
	Subtitles string `json:"subtitles"`
	From      int    `json:"from"`
}) (any, error) {
	was, cues, version, err := h.subtitles().Read(a.Subtitles)
	if err != nil {
		return nil, mcp.Refusal("There are no subtitles like that, or the file has been moved. See list_subtitles.")
	}
	type row struct {
		shoots.Cue
		At string `json:"at"`
	}
	rows := []row{}
	v := object{"shoot": was.Name, "timeline": was.Timeline, "engine": was.Engine, "version": version, "count": len(cues)}
	for _, c := range cues {
		if c.Number < a.From {
			continue
		}
		if len(rows) == cuesAtOnce {
			v["next"] = c.Number
			break
		}
		at := int(c.Start)
		rows = append(rows, row{c, fmt.Sprintf("%d:%02d:%02d", at/3600, at/60%60, at%60)})
	}
	v["lines"] = rows
	return v, nil
}

func (a asker) correctSubtitles(_ context.Context, args struct {
	Subtitles string `json:"subtitles"`
	Version   string `json:"version"`
	Lines     []struct {
		Number int    `json:"number"`
		Text   string `json:"text"`
	} `json:"lines"`
}) (any, error) {
	texts := map[int]string{}
	for _, l := range args.Lines {
		texts[l.Number] = l.Text
	}
	if len(texts) == 0 || len(texts) < len(args.Lines) {
		return nil, mcp.Refusal("Give each subtitle that changes, once.")
	}
	a.subtitlesMu.Lock()
	defer a.subtitlesMu.Unlock()
	kept, version, err := a.subtitles().Correct(args.Subtitles, args.Version, texts)
	switch {
	case errors.Is(err, shoots.ErrNoSubtitles):
		return nil, mcp.Refusal("There are no subtitles like that, or the file has been moved. See list_subtitles.")
	case errors.Is(err, shoots.ErrChanged):
		return nil, mcp.Refusal("The file has changed since you read it. Read it again with read_subtitles.")
	case err != nil:
		return nil, mcp.Refusal("Nothing more was done: " + err.Error() + ".")
	}
	return object{"corrected": len(texts), "version": version, "first_version_kept_as": filepath.Base(kept),
		"note": "If the person has put these subtitles on a timeline already, they need to bring the file in again."}, nil
}
