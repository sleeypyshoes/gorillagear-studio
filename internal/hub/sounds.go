package hub

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/library"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
)

// Sounds and music for an edit, on the Editor page and for an AI: the stock
// that comes with Studio, and the person's own (internal/library). Nothing
// here is about one editing app.

const (
	soundsAt     = "/api/sounds"
	soundsWait   = 3 * time.Second  // a folder in a cloud can take longer. The rest comes with the next look
	soundsForAI  = 20 * time.Second // an AI asks once, so it is worth waiting for
	mostSound    = 1 << 30
	soundsAPage  = 40
	mostSoundsAI = 12
	mostHanded   = 200 // files an AI hands over at once
)

func soundProblem(err error) error {
	var p library.Problem
	var most *http.MaxBytesError
	switch {
	case errors.As(err, &p):
		return problem(http.StatusConflict, "%s", string(p))
	case errors.As(err, &most):
		return problem(http.StatusRequestEntityTooLarge, "That file is too big. A sound can be up to 1 GB.")
	}
	return err
}

// soundInto copies a sound, by its id from find_sounds, into the Sounds folder
// inside folder, and gives the copy's full path. A copy that is there already
// is used again, and its licence is noted beside it.
func (h *Hub) soundInto(id, folder string) (library.Sound, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), soundsForAI)
	defer cancel()
	return h.sounds.Into(ctx, id, folder)
}

// ---- The page

type soundsPage struct {
	Own        []library.Sound  `json:"own"`
	OwnTotal   int              `json:"own_total"`
	Stock      []library.Sound  `json:"stock"`
	StockTotal int              `json:"stock_total"`
	Folders    []library.Folder `json:"folders"`
	Looking    bool             `json:"looking"` // more of the person's own may still come
	Change     bool             `json:"change"`  // folders can be chosen here
	Machine    string           `json:"machine"`
}

type soundsAsk struct {
	Do      string `json:"do"`
	Folder  string `json:"folder"`
	Licence string `json:"licence"`
}

func (h *Hub) soundRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+soundsAt, func(w http.ResponseWriter, r *http.Request) { answer(w, h.soundsPage(r), nil) })
	mux.HandleFunc("GET "+soundsAt+"/file/{id}", func(w http.ResponseWriter, r *http.Request) {
		s, ok := h.sounds.Get(r.Context(), r.PathValue("id"))
		if !ok {
			answer(w, nil, problem(http.StatusNotFound, "That sound has moved or gone."))
			return
		}
		f, name, at, err := h.sounds.Open(s)
		if err != nil {
			answer(w, nil, soundProblem(err))
			return
		}
		defer f.Close()
		w.Header().Set("Content-Type", soundTypes[strings.ToLower(filepath.Ext(name))])
		http.ServeContent(w, r, name, at, f)
	})
	mux.HandleFunc("POST "+soundsAt, func(w http.ResponseWriter, r *http.Request) {
		var ask soundsAsk
		err := body(r, &ask)
		if err == nil {
			err = h.soundsDo(r, ask)
		}
		answer(w, struct{}{}, soundProblem(err))
	})
	mux.HandleFunc("POST "+soundsAt+"/add", func(w http.ResponseWriter, r *http.Request) {
		s, err := h.sounds.Add(r.URL.Query().Get("name"), r.URL.Query().Get("licence"), http.MaxBytesReader(w, r.Body, mostSound))
		answer(w, s, soundProblem(err))
	})
}

var soundTypes = map[string]string{".wav": "audio/wav", ".aif": "audio/aiff", ".aiff": "audio/aiff", ".mp3": "audio/mpeg", ".flac": "audio/flac", ".m4a": "audio/mp4"}

func (h *Hub) soundsPage(r *http.Request) soundsPage {
	q := r.URL.Query()
	most, _ := strconv.Atoi(q.Get("most"))
	most = min(max(most, soundsAPage), 1000)
	ctx, cancel := context.WithTimeout(r.Context(), soundsWait)
	defer cancel()
	own, folders, looking := h.sounds.Own(ctx)
	ask := library.Ask{Words: q.Get("find"), Kind: q.Get("kind")}
	own, stock := library.Find(own, ask), library.Find(library.Stock(), ask)
	page := soundsPage{OwnTotal: len(own), StockTotal: len(stock), Own: own[:min(most, len(own))], Stock: stock[:min(most, len(stock))],
		Folders: folders, Looking: looking, Change: isLocal(r) && h.Kind != "iphone", Machine: h.Machine}
	if page.Folders == nil {
		page.Folders = []library.Folder{}
	}
	if !page.Change { // where things are on this machine is nobody else's business
		for i := range page.Folders {
			page.Folders[i].Path = filepath.Base(page.Folders[i].Path)
		}
	}
	return page
}

func (h *Hub) soundsDo(r *http.Request, ask soundsAsk) error {
	if ask.Do == "again" {
		h.sounds.Again()
		return nil
	}
	if !isLocal(r) {
		return problem(http.StatusForbidden, "Choose folders on the machine itself.")
	}
	switch ask.Do {
	case "folder":
		folder, err := cleanFolder(ask.Folder)
		if err != nil {
			return err
		}
		return h.sounds.AddFolder(folder, ask.Licence)
	case "drop":
		return h.sounds.DropFolder(ask.Folder)
	case "note":
		return h.sounds.Note(ask.Folder, ask.Licence)
	}
	return problem(http.StatusBadRequest, "That wasn't understood.")
}

// ---- For an AI

func (h *Hub) soundTools(who connect.AI) []mcp.Tool {
	a := asker{h, who}
	list := []mcp.Tool{{Name: "find_sounds", Title: "Find sounds and music", Reads: true,
		Description: "Find sound effects and music for an edit by what they are like: the person's own, and the stock that comes with Studio. Use one of their own when it fits as well. Each has an id, which the tools that put a sound on a timeline take. You can't hear them, so go by the words and the length, and let the person listen on the Sounds tab of Studio's Editor page. If free is false, tell the person what the licence says before it goes in anything they publish. With no words it lists the groups there are.",
		Input: object{"words": text("What it is like, in a few plain words, such as: old door creaking, soft whoosh, calm piano"), "kind": pick("Only one kind", library.Effect, library.Music),
			"longest": seconds("Leave out any that are longer")},
		Do: withArgs(h.findSounds)}}
	if !who.Does() {
		return list
	}
	return append(list, mcp.Tool{Name: "add_sounds", Title: "Add the person's own sounds", Required: []string{"paths"},
		Description: "Add sounds the person already has, by where they are on this machine. A file is copied into Studio. A folder stays where it is, and Studio keeps up with what is in it from then on, so give one only when the person named it. WAV, AIFF, MP3, FLAC and M4A. Giving the same one again changes what is noted about its licence. A file that was only attached to your chat isn't on this machine: ask where it is, or let them add it on the Sounds tab of the Editor page.",
		Input: object{"paths": object{"type": "array", "minItems": 1, "maxItems": mostHanded, "items": text("A full path to a file or a folder")},
			"licence": text("What the person says they may be used for, in their words, such as: bought from Artlist. Leave it out if they didn't say, and never guess")},
		Do: withArgs(a.addSounds)})
}

func (h *Hub) findSounds(ctx context.Context, args struct {
	Words   string  `json:"words"`
	Kind    string  `json:"kind"`
	Longest float64 `json:"longest"`
}) (any, error) {
	ctx, cancel := context.WithTimeout(ctx, soundsForAI)
	defer cancel()
	own, folders, looking := h.sounds.Own(ctx)
	got := object{}
	if looking {
		got["still_looking"] = "The person's folders are still being looked through, so there may be more of their own in a minute."
	}
	for _, f := range folders {
		if f.Gone {
			got["missing"] = "One of the person's folders can't be found now: " + f.Path
		}
	}
	ask := library.Ask{Words: args.Words, Kind: args.Kind, Longest: args.Longest}
	mine, stock := library.Find(own, ask), library.Find(library.Stock(), ask)
	if strings.TrimSpace(args.Words) == "" || len(mine)+len(stock) == 0 {
		ask.Words = ""
		got["found"] = 0
		got["own_groups"], got["stock_groups"] = library.Groups(library.Find(own, ask)), library.Groups(library.Find(library.Stock(), ask))
		got["next"] = "Ask again with other words. The names of the groups work too."
		return got, nil
	}
	got["own"], got["own_found"] = mine[:min(len(mine), mostSoundsAI)], len(mine)
	got["stock"], got["stock_found"] = stock[:min(len(stock), mostSoundsAI)], len(stock)
	return got, nil
}

func (a asker) addSounds(ctx context.Context, args struct {
	Paths   []string `json:"paths"`
	Licence string   `json:"licence"`
}) (any, error) {
	if len(args.Paths) == 0 || len(args.Paths) > mostHanded {
		return nil, mcp.Refusal("Give between 1 and " + strconv.Itoa(mostHanded) + " paths.")
	}
	added, folders, wrong := []library.Sound{}, []string{}, []string{}
	for _, given := range args.Paths {
		if ctx.Err() != nil {
			break
		}
		path, err := cleanFolder(given)
		if err != nil {
			wrong = append(wrong, "There's nothing at "+given)
			continue
		}
		if st, err := os.Stat(path); err == nil && st.IsDir() {
			if err = a.sounds.AddFolder(path, args.Licence); err == nil {
				folders = append(folders, path)
				continue
			}
			wrong = append(wrong, soundWrong(given, err))
			continue
		}
		s, err := a.addSound(path, args.Licence)
		if err != nil {
			wrong = append(wrong, soundWrong(given, err))
			continue
		}
		added = append(added, s)
	}
	got := object{"added": added}
	if len(folders) > 0 {
		got["folders"] = folders
		got["next"] = "find_sounds has what is in the folders. A big one takes a minute the first time."
	}
	if len(wrong) > 0 {
		got["not_added"] = wrong
	}
	if len(added)+len(folders) == 0 {
		return nil, mcp.Refusal(strings.Join(wrong, "\n"))
	}
	what := "Add " + strconv.Itoa(len(added)) + " of your sounds"
	if len(folders) > 0 {
		what = "Add a folder of your sounds"
	} else if len(added) == 1 {
		what = "Add your sound " + added[0].Title
	}
	return a.did(what, got, nil)
}

func soundWrong(path string, err error) string {
	var p library.Problem
	if errors.As(err, &p) {
		return string(p)
	}
	return path + " couldn't be read."
}

func (h *Hub) addSound(path, licence string) (library.Sound, error) {
	if !library.IsSound(path) { // before it is opened: it could be anything
		return library.Sound{}, library.Problem(filepath.Base(path) + " isn't a sound Studio can use. It takes WAV, AIFF, MP3, FLAC and M4A.")
	}
	st, err := os.Stat(path)
	if err != nil {
		return library.Sound{}, err
	}
	if !st.Mode().IsRegular() || st.Size() > mostSound {
		return library.Sound{}, library.Problem(filepath.Base(path) + " is too big. A sound can be up to 1 GB.")
	}
	f, err := os.Open(path)
	if err != nil {
		return library.Sound{}, err
	}
	defer f.Close()
	return h.sounds.Add(filepath.Base(path), licence, f)
}
