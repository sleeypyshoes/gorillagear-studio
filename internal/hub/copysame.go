package hub

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Two machines that are kept the same after a copy. The one that asked for the copy looks at the other now and then, as it knows
// where that is. Each thing has the time it was last changed by a person, and the later one goes to the other machine. With three
// machines, a change goes round by the one that the others look at.
//
// Everything is locked with a key that both made during the copy, which somebody allowed. Taking something away stays on that machine:
// deleting a key here never deletes it there, and it doesn't come back by itself either.
//
// The cameras aren't in this. They go along with Use them here (setup.go).

const sameEvery = 30 * time.Second

type copyPeer struct {
	ID      string   `json:"id"` // of the copy, the same on both
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Key     []byte   `json:"key"`
	Groups  []string `json:"groups"`
	Machine string   `json:"machine,omitempty"` // where it is reached. "": it comes here
	At      int64    `json:"at,omitempty"`      // when both were last the same
	Error   string   `json:"error,omitempty"`
}

// mark says what was here when last looked, and when it was changed.
type mark struct {
	Sum string `json:"sum"` // "": taken away
	At  int64  `json:"at"`
}

type copies struct {
	Version int             `json:"version"`
	Peers   []copyPeer      `json:"peers"`
	Marks   map[string]mark `json:"marks"`
	Asked   []string        `json:"asked,omitempty"` // linked machines that the person doesn't want kept the same
}

func (k *copies) drop(id string) {
	k.Peers = slices.DeleteFunc(k.Peers, func(p copyPeer) bool { return p.ID == id })
}

// add keeps one for each machine.
func (k *copies) add(p copyPeer) {
	k.Peers = slices.DeleteFunc(k.Peers, func(o copyPeer) bool {
		return o.Name == p.Name && o.Kind == p.Kind && (o.Machine == "") == (p.Machine == "")
	})
	k.Peers = append(k.Peers, p)
}

func keepable(groups []string) bool {
	return slices.ContainsFunc(groups, func(g string) bool { return g != copyCameras })
}

func (h *Hub) readCopies() copies {
	k := copies{Version: 1}
	if err := suite.ReadShared(filepath.Join(h.Dir, copyFile), &k); err != nil || k.Version != 1 {
		k = copies{Version: 1}
	}
	if k.Marks == nil {
		k.Marks = map[string]mark{}
	}
	return k
}

func (h *Hub) copiesNow() copies {
	h.copying.file.Lock()
	defer h.copying.file.Unlock()
	return h.readCopies()
}

func (h *Hub) changeCopies(change func(*copies)) error {
	h.copying.file.Lock()
	defer h.copying.file.Unlock()
	k := h.readCopies()
	before, _ := json.Marshal(k)
	change(&k)
	if after, _ := json.Marshal(k); string(after) == string(before) {
		return nil
	}
	return suite.WriteJSON(filepath.Join(h.Dir, copyFile), k)
}

type sameItem struct {
	Value json.RawMessage `json:"value"`
	At    int64           `json:"at"`
}

// sameSaid is what they tell each other, locked.
type sameSaid struct {
	At    int64               `json:"at"` // now, there
	Marks map[string]mark     `json:"marks,omitempty"`
	Items map[string]sameItem `json:"items,omitempty"`
	Want  []string            `json:"want,omitempty"`
	Rooms bool                `json:"rooms,omitempty"` // this Studio can copy 3D rooms too
}

type sameSent struct {
	ID     string `json:"id"`
	Nonce  []byte `json:"nonce"` // the answer is for this question only
	Sealed []byte `json:"sealed"`
}

// marked looks at what is here now, and marks what changed since the last time.
func (h *Hub) marked(ctx context.Context, groups []string) (map[string]mark, map[string]json.RawMessage, error) {
	groups = slices.DeleteFunc(slices.Clone(groups), func(g string) bool { return g == copyCameras })
	items, failed := h.copyItems(ctx, groups, false)
	known := func(item string) bool { // whether not finding it means that it isn't there
		id := appOf(item)
		return failed[groupOf(item)] == "" && (id == "" || h.usable(ctx, id, false))
	}
	now, marks := time.Now().UnixMilli(), map[string]mark{}
	err := h.changeCopies(func(k *copies) {
		for item, v := range items {
			sum := sumOf(v)
			if m, ok := k.Marks[item]; !ok {
				k.Marks[item] = mark{sum, 1} // as it was before anybody changed it
			} else if m.Sum != sum {
				k.Marks[item] = mark{sum, max(now, m.At+1)}
			}
		}
		for item, m := range k.Marks {
			if !slices.Contains(groups, groupOf(item)) {
				continue
			}
			if items[item] == nil && m.Sum != "" && known(item) {
				k.Marks[item] = mark{"", max(now, m.At+1)}
			}
			if known(item) {
				marks[item] = k.Marks[item]
			}
		}
	})
	return marks, items, err
}

// newer: whether theirs is to replace mine.
func newer(theirs, mine mark, here bool) bool {
	return theirs.Sum != "" && theirs.Sum != mine.Sum && (!here || theirs.At > mine.At)
}

// taken puts in what came from the other machine, where it is newer.
func (h *Hub) taken(ctx context.Context, groups []string, came map[string]sameItem, mine map[string]mark) error {
	items := map[string]json.RawMessage{}
	for item, x := range came {
		m, here := mine[item]
		if id := appOf(item); id != "" && !h.usable(ctx, id, false) || !slices.Contains(groups, groupOf(item)) || !newer(mark{sumOf(x.Value), x.At}, m, here) {
			continue
		}
		items[item] = x.Value
	}
	if len(items) == 0 {
		return nil
	}
	put, failed := h.putItems(ctx, items)
	// What it became here can differ a little from what came, which isn't a change that somebody made.
	is, _ := h.copyItems(ctx, groups, false)
	err := h.changeCopies(func(k *copies) {
		for _, item := range put {
			k.Marks[item] = mark{sumOf(is[item]), came[item].At}
		}
	})
	for _, group := range copyGroups {
		if failed[group] != "" {
			err = cmpErr(err, problem(http.StatusConflict, "%s: %s", copyNames[group], failed[group]))
		}
	}
	return err
}

// markCopied: what has just been copied is as old as it can be, so that it doesn't look like a change made here.
func (h *Hub) markCopied(ctx context.Context, groups, put []string) {
	is, _ := h.copyItems(ctx, groups, false)
	if err := h.changeCopies(func(k *copies) {
		for _, item := range put {
			if v := is[item]; v != nil {
				k.Marks[item] = mark{sumOf(v), 1}
			}
		}
	}); err != nil {
		log.Print(err)
	}
}

func cmpErr(first, second error) error {
	if first != nil {
		return first
	}
	return second
}

// sameAsked answers the machine that looks here.
func (h *Hub) sameAsked(r *http.Request) (sameSent, error) {
	var sent sameSent
	if json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxSetup)).Decode(&sent) != nil || len(sent.Nonce) != 16 {
		return sent, problem(http.StatusBadRequest, "That wasn't understood.")
	}
	k := h.copiesNow()
	i := slices.IndexFunc(k.Peers, func(p copyPeer) bool { return p.ID == sent.ID && p.Machine == "" })
	if i < 0 {
		return sent, errCopyGone
	}
	p := k.Peers[i]
	lock, err := lockWith(p.Key)
	if err != nil {
		return sent, err
	}
	plain, err := lock.Open(nil, nil, sent.Sealed, append([]byte("ask "), sent.Nonce...))
	var said sameSaid
	if err != nil || json.Unmarshal(plain, &said) != nil {
		return sent, problem(http.StatusForbidden, "That isn't from the device it says it is.")
	}
	if !h.copying.doing.TryLock() {
		return sent, problem(http.StatusConflict, "Something is being copied there just now.")
	}
	defer h.copying.doing.Unlock()
	if err := h.roomsToo(&p, said.Rooms); err != nil {
		return sent, err
	}
	marks, items, err := h.marked(r.Context(), p.Groups)
	if err != nil {
		return sent, err
	}
	back := sameSaid{At: time.Now().UnixMilli(), Rooms: true, Items: map[string]sameItem{}}
	if len(said.Items) > 0 {
		err = h.taken(r.Context(), p.Groups, said.Items, marks)
	} else {
		for item, m := range marks {
			theirs, there := said.Marks[item]
			if newer(m, theirs, there) && items[item] != nil {
				back.Items[item] = sameItem{items[item], m.At}
			}
		}
		for item, m := range said.Marks {
			mine, here := marks[item]
			if slices.Contains(p.Groups, groupOf(item)) && newer(m, mine, here) && (appOf(item) == "" || h.usable(r.Context(), appOf(item), false)) {
				back.Want = append(back.Want, item)
			}
		}
	}
	h.noteSame(p.ID, err)
	if err != nil {
		return sent, err
	}
	data, err := json.Marshal(back)
	if err != nil {
		return sent, err
	}
	return sameSent{ID: p.ID, Nonce: sent.Nonce, Sealed: lock.Seal(nil, nil, data, append([]byte("answer "), sent.Nonce...))}, nil
}

func (h *Hub) noteSame(id string, err error) {
	if e := h.changeCopies(func(k *copies) {
		for i := range k.Peers {
			if p := &k.Peers[i]; p.ID == id {
				if p.Error = ""; err != nil {
					p.Error = sayWhy(err)
				} else if now := time.Now().UnixMilli(); now-p.At > 5*60_000 { // not written every half a minute, for the SD card
					p.At = now
				}
			}
		}
	}); e != nil {
		log.Print(e)
	}
}

func (h *Hub) keepSame(stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case <-time.After(sameEvery):
		}
		for _, p := range h.copiesNow().Peers {
			if p.Machine != "" {
				h.lookSame(p)
			}
		}
	}
}

// lookSame brings this machine and one other to the same.
func (h *Hub) lookSame(p copyPeer) {
	if !h.copying.doing.TryLock() {
		return
	}
	defer h.copying.doing.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	err := h.oneSame(ctx, p)
	var gone Problem
	switch {
	case errors.Is(err, errAway): // it is off, which is fine
		return
	case errors.Is(err, errCopyGone): // stopped there, or its accounts were taken off
		if err := h.changeCopies(func(k *copies) { k.drop(p.ID) }); err != nil {
			log.Print(err)
		}
		return
	case errors.As(err, &gone) && gone.Status == http.StatusNotFound: // that machine was taken off here
		h.changeCopies(func(k *copies) { k.drop(p.ID) })
		return
	}
	h.noteSame(p.ID, err)
}

// roomsToo: two that were kept the same before Studio could copy 3D rooms have those the same as well, once both can. They belong with
// the cameras and lights, which somebody said yes to.
func (h *Hub) roomsToo(p *copyPeer, theyCan bool) error {
	if !theyCan || !slices.Contains(p.Groups, copyCameras) || slices.Contains(p.Groups, copyRooms) {
		return nil
	}
	p.Groups = append(slices.Clone(p.Groups), copyRooms)
	return h.changeCopies(func(k *copies) {
		for i := range k.Peers {
			if k.Peers[i].ID == p.ID {
				k.Peers[i].Groups = p.Groups
			}
		}
	})
}

func (h *Hub) oneSame(ctx context.Context, p copyPeer) error {
	marks, items, err := h.marked(ctx, p.Groups)
	if err != nil {
		return err
	}
	back, err := h.tellSame(ctx, p, sameSaid{Marks: marks})
	if err != nil {
		return err
	}
	had := len(p.Groups)
	if err := h.roomsToo(&p, back.Rooms); err != nil || len(p.Groups) > had {
		return err // the next look has the rooms in it, and which of them were taken away here
	}
	if err := h.taken(ctx, p.Groups, back.Items, marks); err != nil {
		return err
	}
	send := map[string]sameItem{}
	for _, item := range back.Want {
		if v := items[item]; v != nil && slices.Contains(p.Groups, groupOf(item)) {
			send[item] = sameItem{v, marks[item].At}
		}
	}
	if len(send) == 0 {
		return nil
	}
	_, err = h.tellSame(ctx, p, sameSaid{Marks: maps.Clone(marks), Items: send})
	return err
}

func (h *Hub) tellSame(ctx context.Context, p copyPeer, said sameSaid) (back sameSaid, err error) {
	lock, err := lockWith(p.Key)
	if err != nil {
		return back, err
	}
	said.At, said.Rooms = time.Now().UnixMilli(), true
	data, err := json.Marshal(said)
	if err != nil {
		return back, err
	}
	nonce := make([]byte, 16)
	rand.Read(nonce)
	var sent sameSent
	if err := h.askSlow(ctx, p.Machine, "/api/copy/same", sameSent{p.ID, nonce, lock.Seal(nil, nil, data, append([]byte("ask "), nonce...))}, &sent); err != nil {
		return back, err
	}
	plain, err := lock.Open(nil, nil, sent.Sealed, append([]byte("answer "), nonce...))
	if err != nil || json.Unmarshal(plain, &back) != nil {
		return back, problem(http.StatusBadGateway, "The other machine's answer wasn't understood.")
	}
	return back, nil
}
