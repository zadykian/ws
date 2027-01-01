package values

import (
	"fmt"
	"slices"
	"strings"
)

// reviewKey is WS_REVIEW's line in a guest's copy, with the knobs' defaults as the host's load
// reads them. The guest named review takes it where its own file sets no WS_REVIEW.
const reviewKey = "WS_REVIEW: {}\n"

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

// ReviewerName is the name of the guest that takes WS_REVIEW, or empty where none does. A guest whose
// own values did not read fails it, as that guest may be the reviewer.
func (i Incus) ReviewerName() (string, error) {
	for _, g := range i.Guests {
		if _, err := g.Own(); err != nil {
			return "", err
		}
	}
	g, _ := i.ReviewGuest()
	return g.Name, nil
}

// ownDefault is the guest's own values where its file sets none: Default's, with WS_REVIEW's
// defaults for the guest named review. A host's reviewer then needs no file, and WS_REVIEW: null
// there turns it off.
func (g Guest) ownDefault() Values {
	v := Default()
	if g.Name == ReviewName {
		r := defaultReview()
		v.Review = &r
	}
	return v
}

// takesReviewKey reports whether the guest takes WS_REVIEW from ownDefault alone, as its file data
// sets none. Its copy then needs reviewKey for the guest to read the same.
func takesReviewKey(own Values, data []byte) bool {
	return own.Review != nil && !namesKey(data, "WS_REVIEW")
}

// reviewCheck refuses WS_REVIEW in two guests' own files: the reviewer App's key reaches one. The
// guest named review takes it with no file, which its WS_REVIEW: null turns off.
func (h Host) reviewCheck() error {
	var names, files []string
	byDefault := ""
	for _, g := range h.Incus.Guests {
		if g.isReviewer() {
			names, files = append(names, g.Name), append(files, g.File())
		}
		if g.isReviewer() && g.pushesReview {
			byDefault = fmt.Sprintf(", or turn %s's default off by WS_REVIEW: null in %s", g.Name, g.File())
		}
	}
	if len(names) > 1 {
		err := fmt.Errorf("WS_REVIEW is set in %s: keep it in one guest alone%s", strings.Join(names, " and "), byDefault)
		return &FileError{Err: err, Mend: "edit " + strings.Join(files, " or ") + " by hand"}
	}
	return nil
}
