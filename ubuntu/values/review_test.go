package values

import (
	"strings"
	"testing"
)

// WS_REVIEW takes each knob's default where it names none, and keeps the one it names.
func TestReviewTakesTheDefaults(t *testing.T) {
	for in, want := range map[string]Review{
		"WS_REVIEW: {}\n":             {Parallel: 5, Rounds: 5, Exchanges: 2},
		"WS_REVIEW: {rounds: 3}\n":    {Parallel: 5, Rounds: 3, Exchanges: 2},
		"WS_REVIEW:\n  parallel: 1\n": {Parallel: 1, Rounds: 5, Exchanges: 2},
	} {
		v, err := Parse([]byte(in))
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if v.Review == nil || *v.Review != want {
			t.Errorf("%q gives %+v, want %+v", in, v.Review, want)
		}
	}
	if v, err := Parse([]byte("WS_BASE_TIMEZONE: UTC\n")); err != nil || v.Review != nil {
		t.Errorf("a file with no WS_REVIEW gives %+v, %v; want none", v.Review, err)
	}
}

// WS_REVIEW refuses a knob below 1, a knob it lacks, and a value that is no mapping.
func TestReviewRefusesWhatItCannotRun(t *testing.T) {
	for in, want := range map[string]string{
		"WS_REVIEW: {parallel: 0}\n":   "WS_REVIEW.parallel is 0: give 1 or more",
		"WS_REVIEW: {rounds: -1}\n":    "WS_REVIEW.rounds is -1: give 1 or more",
		"WS_REVIEW: {exchanges: 0}\n":  "WS_REVIEW.exchanges is 0: give 1 or more",
		"WS_REVIEW: {threads: 2}\n":    "field threads not found",
		"WS_REVIEW: true\n":            "cannot unmarshal",
		"WS_REVIEW: {parallel: two}\n": "cannot unmarshal",
	} {
		if _, err := Parse([]byte(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want an error with %q", in, err, want)
		}
	}
}

// The guest whose own file takes WS_REVIEW is the reviewer's, and a host gives that key to one
// guest at most.
func TestTheHostTakesOneReviewGuest(t *testing.T) {
	h := loadedHost(t, labAndBuild, map[string]string{"lab": plainBuild, "build": "WS_REVIEW: {parallel: 2}\n"})
	g, ok := h.Incus.ReviewGuest()
	if !ok || g.Name != "build" || g.Review() == nil || g.Review().Parallel != 2 || h.Incus.Guests[0].Review() != nil {
		t.Errorf("ReviewGuest = %s, %v; want build alone", g.Name, ok)
	}
	if _, ok := loadedHost(t, labAndBuild, map[string]string{"lab": plainBuild}).Incus.ReviewGuest(); ok {
		t.Error("a host whose guests hold no WS_REVIEW gave one the reviewer's")
	}
	err := loadErr(labAndBuild, map[string]string{"lab": "WS_REVIEW: {}\n", "build": "WS_REVIEW: {}\n"})
	if err == nil || !strings.Contains(err.Error(), "WS_REVIEW is set in lab and build: keep it in one guest alone") {
		t.Errorf("two reviewer guests: %v", err)
	}
}

// A guest whose own file does not read is no reviewer, and fails the host's load no more than
// another key's would.
func TestAGuestsBadReviewFileIsItsOwn(t *testing.T) {
	h := loadedHost(t, labAndBuild, map[string]string{"lab": "WS_REVIEW: {parallel: 0}\n"})
	if _, ok := h.Incus.ReviewGuest(); ok {
		t.Error("a guest whose file did not read is the reviewer's")
	}
	if _, err := h.Incus.Guests[0].Own(); err == nil || !strings.Contains(err.Error(), "WS_REVIEW.parallel is 0") {
		t.Errorf("lab's own values: %v, want the knob's reason", err)
	}
}
