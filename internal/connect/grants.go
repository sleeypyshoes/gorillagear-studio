package connect

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"slices"
	"strings"
	"time"
)

// An AI on the internet, such as ChatGPT, can't be handed a key. The person
// types the key in once, on a page of the hub's own, and the AI gets a sign-in:
// a pass that lasts an hour, and a renewal to swap for the next one. They go
// when the connection is removed. Like keys, only their sums are kept.

const (
	passStart    = "gga_"
	renewalStart = "ggr_"
	PassFor      = time.Hour
	renewalFor   = 90 * 24 * time.Hour // unused for this long, it ends
	lostFor      = time.Minute         // how long a swapped renewal still works, in case the answer got lost
	mostGrants   = 10
	mostPasses   = 4
)

type Grant struct {
	Client  string `json:"client"` // who asked for it, as they registered
	Renewal string `json:"renewal_sha256"`
	Before  string `json:"before_sha256,omitempty"` // the renewal it was swapped for
	Swapped int64  `json:"swapped,omitempty"`
	Used    int64  `json:"used"`
	Passes  []Pass `json:"passes"`
}

type Pass struct {
	Sum   string `json:"sha256"`
	Until int64  `json:"until"`
}

// ErrSignIn is for a sign-in that is over, was never there, or is someone else's.
var ErrSignIn = errors.New("that sign-in is over")

func same(sumKept, secret string) bool {
	return sumKept != "" && subtle.ConstantTimeCompare([]byte(sumKept), []byte(sum(secret))) == 1
}

func (g *Grant) pass(now time.Time) string {
	pass := passStart + strings.ToLower(rand.Text())
	g.Passes = slices.DeleteFunc(g.Passes, func(p Pass) bool { return p.Until <= now.UnixMilli() })
	if len(g.Passes) >= mostPasses {
		g.Passes = g.Passes[1:]
	}
	g.Passes = append(g.Passes, Pass{sum(pass), now.Add(PassFor).UnixMilli()})
	g.Used = now.UnixMilli()
	return pass
}

func (g Grant) over(now time.Time) bool { return now.Sub(time.UnixMilli(g.Used)) > renewalFor }

// SignIn starts a sign-in for a connection.
func (s Store) SignIn(id, client string, now time.Time) (pass, renewal string, err error) {
	err = s.change(func(st *Settings) error {
		i := slices.IndexFunc(st.AIs, func(a AI) bool { return a.ID == id })
		if i < 0 || !st.On {
			return ErrSignIn
		}
		a := &st.AIs[i]
		a.Grants = slices.DeleteFunc(a.Grants, func(g Grant) bool { return g.over(now) })
		if len(a.Grants) >= mostGrants {
			a.Grants = a.Grants[1:]
		}
		renewal = renewalStart + strings.ToLower(rand.Text())
		g := Grant{Client: client, Renewal: sum(renewal)}
		pass = g.pass(now)
		a.Grants = append(a.Grants, g)
		return nil
	})
	return pass, renewal, err
}

// Renew gives the next pass. With swap it also gives a new renewal, and the old
// one ends.
func (s Store) Renew(old, client string, swap bool, now time.Time) (pass, renewal string, err error) {
	if !strings.HasPrefix(old, renewalStart) {
		return "", "", ErrSignIn
	}
	err = s.change(func(st *Settings) error {
		if !st.On {
			return ErrSignIn
		}
		for i := range st.AIs {
			for j := range st.AIs[i].Grants {
				g := &st.AIs[i].Grants[j]
				lately := now.Sub(time.UnixMilli(g.Swapped)) <= lostFor
				if !same(g.Renewal, old) && !(lately && same(g.Before, old)) {
					continue
				}
				if g.Client != client || g.over(now) {
					return ErrSignIn
				}
				renewal = old
				if swap {
					renewal = renewalStart + strings.ToLower(rand.Text())
					if same(g.Renewal, old) {
						g.Before, g.Swapped = g.Renewal, now.UnixMilli()
					}
					g.Renewal = sum(renewal)
				}
				pass = g.pass(now)
				return nil
			}
		}
		return ErrSignIn
	})
	return pass, renewal, err
}

// SignOut ends the sign-in that a pass or a renewal belongs to.
func (s Store) SignOut(secret string) error {
	now, err := s.Settings()
	if err != nil {
		return err
	}
	its := func(g Grant) bool {
		return same(g.Renewal, secret) || slices.ContainsFunc(g.Passes, func(p Pass) bool { return same(p.Sum, secret) })
	}
	if !slices.ContainsFunc(now.AIs, func(a AI) bool { return slices.ContainsFunc(a.Grants, its) }) {
		return nil
	}
	return s.change(func(st *Settings) error {
		for i := range st.AIs {
			st.AIs[i].Grants = slices.DeleteFunc(st.AIs[i].Grants, its)
		}
		return nil
	})
}

// WhoSignedIn finds the connection a pass belongs to.
func (s Store) WhoSignedIn(pass string, at time.Time) (AI, bool) {
	now, err := s.Settings()
	if err != nil || !now.On || !strings.HasPrefix(pass, passStart) {
		return AI{}, false
	}
	for _, a := range now.AIs {
		for _, g := range a.Grants {
			for _, p := range g.Passes {
				if same(p.Sum, pass) && at.UnixMilli() < p.Until {
					s.seen(a)
					return a, true
				}
			}
		}
	}
	return AI{}, false
}
