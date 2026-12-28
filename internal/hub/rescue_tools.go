package hub

import (
	"context"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
)

// Rescue footage for an AI: the same as on the page (rescue.go).

func (h *Hub) rescueTools(who connect.AI) []mcp.Tool {
	a := asker{h, who}
	list := []mcp.Tool{{Name: "rescue_status", Title: "See lost clips and repairs", Reads: true,
		Description: "Rescue footage: getting lost clips back from a camera card that was formatted, had clips deleted or won't open, and repairing videos that won't play. It gives the cards in this machine, how far looking or saving is, the clips that were found by day, and how the last repair went. A card that was hired out can hold other people's clips, so show the days and let the person choose. If footage was lost, tell them first to stop using that card: anything new on it can write over the lost clips.",
		Do:          plainTool(a.rescueStatus)}}
	if !who.Does() {
		return list
	}
	return append(list,
		mcp.Tool{Name: "rescue_card", Title: "Look for lost clips on a card", Required: []string{"do"},
			Description: "look reads a card from start to end, which takes minutes, and never changes it. save writes the clips it found to a new folder on this machine, never to the card, and checks them. stop ends either. Ask rescue_status how far it is. A whole clip comes back as it was; one with only its ending left goes in a folder called Partly saved.",
			Input: object{"do": pick("What to do", "look", "save", "stop"), "card": text("With look: its id, from rescue_status"),
				"clips": object{"type": "array", "items": object{"type": "integer"}, "maxItems": 5000, "description": "With save: the numbers of the clips the person wants, from rescue_status"}},
			Do: withArgs(a.rescueCard)},
		mcp.Tool{Name: "repair_video", Title: "Repair a video", Required: []string{"path"},
			Description: "Make a new copy of an MP4 or MOV that won't play because the recording or the copy stopped, beside the broken one, which isn't changed. It learns from a good video of the same camera at the same settings, and finds one by itself if none is given. Ask rescue_status how it went. You can't see whether the picture is right, so ask the person to watch it before anything is deleted.",
			Input:       object{"path": text("The full path of the broken video"), "good": text("The full path of a good one from the same camera at the same settings. Leave it out for Studio to find one")}, Do: withArgs(a.repairForAI)})
}

func (a asker) rescueStatus(context.Context) (any, error) {
	cards, can := a.cardsNow()
	_, where := a.rescueInto()
	s := &a.rescue
	s.mu.Lock()
	defer s.mu.Unlock()
	out := object{"doing": s.phase, "cards_can_be_read_here": can}
	if s.phase == resIdle {
		out["doing"] = "nothing"
		list := []rescueCard{}
		for _, d := range cards {
			list = append(list, shownCard(d))
		}
		out["cards"] = list
	}
	if s.all > 0 && (s.phase == resLooking || s.phase == resSaving || s.phase == resCopying) {
		out["percent"] = min(100, s.done*100/s.all)
	}
	if s.wrong != "" {
		out["problem"] = s.wrong
	}
	if s.phase == resFound {
		out["days"], out["would_be_saved_in"] = daysOf(s.found.Clips), where
		if s.found.Unknown > 0 {
			out["could_not_be_put_together"] = s.found.Unknown
		}
	}
	if s.saved != nil {
		out["saved"] = *s.saved
	}
	if s.fix != "" {
		out["repairing"] = s.fix
	}
	if s.fixed != nil {
		out["repaired"] = *s.fixed
	}
	return out, nil
}

func (a asker) rescueCard(_ context.Context, args struct {
	Do    string `json:"do"`
	Card  string `json:"card"`
	Clips []int  `json:"clips"`
}) (any, error) {
	next := object{"next": "Ask rescue_status how far it is."}
	switch args.Do {
	case "look":
		return a.did("Look for lost clips on a card", next, a.lookAtCard(args.Card, ""))
	case "save":
		return a.did("Save clips from a card", next, a.saveClips(args.Clips))
	case "stop":
		a.stopRescue()
		return object{"stopped": true}, nil
	}
	return nil, mcp.Refusal("Pick one of: look, save, stop.")
}

func (a asker) repairForAI(_ context.Context, args struct {
	Path string `json:"path"`
	Good string `json:"good"`
}) (any, error) {
	name := args.Path[strings.LastIndexAny(args.Path, `/\`)+1:]
	return a.did("Repair the video "+name, object{"next": "Ask rescue_status how it went."}, a.repairVideo(args.Path, args.Good))
}
