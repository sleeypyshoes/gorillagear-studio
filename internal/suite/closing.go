package suite

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// Quit asks an app on this machine to close, or with ask only whether it could. It answers what the app is busy with ("" if
// nothing), and whether the app understood: one from before Studio could ask doesn't. gently: not while a page of it is open.
func Quit(ctx context.Context, a App, only, gently bool) (busy string, understood bool) {
	if a.Port <= 0 {
		return "", false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	method, said := http.MethodPost, []byte(nil)
	if only {
		method = http.MethodGet
	} else {
		said, _ = json.Marshal(map[string]bool{"gently": gently})
	}
	req, err := http.NewRequestWithContext(ctx, method, LocalURL(a.Port)+"/api/quit", bytes.NewReader(said))
	if err != nil {
		return "", false
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := Client.Do(req)
	if err != nil {
		return "", false
	}
	defer res.Body.Close()
	var is struct {
		Busy *string `json:"busy"`
	}
	bad := ReadJSON(res.Body, &is) != nil
	switch {
	case res.StatusCode == http.StatusConflict && !bad && is.Busy != nil:
		if *is.Busy == "" {
			return "", false // it isn't busy, and can't close itself
		}
		return *is.Busy, true
	case res.StatusCode == http.StatusOK && !bad:
		if is.Busy != nil {
			return *is.Busy, true
		}
		return "", true
	}
	return "", false
}

// Closed is how CloseParts went.
type Closed struct {
	Busy []App // these are in the middle of something, and none was closed
	What string
	Open []App // these are still open: they are too old to be asked, or won't go
}

// CanClose looks what CloseParts would find.
func CanClose(ctx context.Context, dir, kind string) Closed {
	c, _ := closable(ctx, dir, kind)
	return c
}

func closable(ctx context.Context, dir, kind string) (c Closed, close []App) {
	for _, a := range Discover(ctx, dir, kind) {
		if !a.Running {
			continue
		}
		busy, understood := Quit(ctx, a, true, false)
		if busy == "" && len(a.Busy) > 0 {
			busy = a.Busy[0]
		}
		if busy != "" {
			c.Busy, c.What = append(c.Busy, a), busy
		} else if understood {
			close = append(close, a)
		} else {
			c.Open = append(c.Open, a)
		}
	}
	return c, close
}

// CloseParts closes every app of the suite that runs on this machine, or none of them if one is busy.
func CloseParts(ctx context.Context, dir, kind string) Closed {
	c, close := closable(ctx, dir, kind)
	if len(c.Busy) > 0 || len(c.Open) > 0 {
		return c
	}
	for _, a := range close {
		if busy, understood := Quit(ctx, a, false, false); busy != "" { // it began something since
			c.Busy, c.What = append(c.Busy, a), busy
			return c
		} else if !understood {
			c.Open = append(c.Open, a)
		}
	}
	for _, a := range close {
		if !gone(ctx, a) {
			c.Open = append(c.Open, a)
		}
	}
	return c
}

// WaitUntilGone waits for a process to end.
func WaitUntilGone(pid int, most time.Duration) {
	for until := time.Now().Add(most); processAlive(pid) && time.Now().Before(until); {
		time.Sleep(200 * time.Millisecond)
	}
}

// gone waits for an app that was asked to close.
func gone(ctx context.Context, a App) bool {
	for range 60 {
		if _, err := Ping(ctx, LocalURL(a.Port)); err != nil && (a.PID <= 0 || !processAlive(a.PID)) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(250 * time.Millisecond):
		}
	}
	return false
}
