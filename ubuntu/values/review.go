package values

import (
	"fmt"
	"slices"
	"strings"
)

// defaultReview is what WS_REVIEW holds where it names no knob.
func defaultReview() Review { return Review{Parallel: 5, Rounds: 5, Exchanges: 2} }

// UnmarshalYAML decodes WS_REVIEW over the defaults, so that WS_REVIEW: {} takes them all. It
// takes yaml's older form, whose unmarshal keeps the file's decoder, which refuses an unknown knob.
func (r *Review) UnmarshalYAML(unmarshal func(any) error) error {
	type plain Review // no UnmarshalYAML, so the decode does not come back here
	p := plain(defaultReview())
	if err := unmarshal(&p); err != nil {
		return err
	}
	*r = Review(p)
	return nil
}

// check refuses a knob below 1: a round needs one place, and the caps one round and one reply.
func (r *Review) check() error {
	if r == nil {
		return nil
	}
	for _, k := range []struct {
		name string
		n    int
	}{{"parallel", r.Parallel}, {"rounds", r.Rounds}, {"exchanges", r.Exchanges}} {
		if k.n < 1 {
			return fmt.Errorf("WS_REVIEW.%s is %d: give 1 or more", k.name, k.n)
		}
	}
	return nil
}

// Review returns the guest's WS_REVIEW, as its own values on the host hold it, or nil.
func (g Guest) Review() *Review {
	if g.own == nil {
		return nil
	}
	return g.own.Review
}

// isReviewer reports whether the guest's own values take WS_REVIEW.
func (g Guest) isReviewer() bool { return g.Review() != nil }

// ReviewGuest returns the guest that takes WS_REVIEW, and whether one does. The host's load
// refuses a second.
func (i Incus) ReviewGuest() (Guest, bool) {
	at := slices.IndexFunc(i.Guests, Guest.isReviewer)
	if at < 0 {
		return Guest{}, false
	}
	return i.Guests[at], true
}

// reviewCheck refuses WS_REVIEW in two guests' own files: the reviewer App's key reaches one.
func (h Host) reviewCheck() error {
	var names []string
	for _, g := range h.Incus.Guests {
		if g.isReviewer() {
			names = append(names, g.Name)
		}
	}
	if len(names) > 1 {
		return fmt.Errorf("WS_REVIEW is set in %s: keep it in one guest alone", strings.Join(names, " and "))
	}
	return nil
}
