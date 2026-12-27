package values

import (
	"reflect"
	"strings"
	"testing"
)

// WS_REVIEW takes each knob's default where it names none, and keeps the one it names.
func TestReviewTakesTheDefaults(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	h := loadedHost(t, labAndBuild, map[string]string{"lab": "WS_REVIEW: {parallel: 0}\n"})
	if _, ok := h.Incus.ReviewGuest(); ok {
		t.Error("a guest whose file did not read is the reviewer's")
	}
	if _, err := h.Incus.Guests[0].Own(); err == nil || !strings.Contains(err.Error(), "WS_REVIEW.parallel is 0") {
		t.Errorf("lab's own values: %v, want the knob's reason", err)
	}
}

// The guest named review takes WS_REVIEW's defaults where its own file sets none, and its copy
// takes the key so that the guest reads the same. A file's knobs push no such key, and null
// turns it off.
func TestTheReviewGuestTakesWSReviewByDefault(t *testing.T) {
	t.Parallel()
	const host = "WS_INCUS_GUESTS:\n  - {name: main}\n  - {name: review}\n" + oneKey
	for name, tc := range map[string]struct {
		file     *string
		review   *Review
		pushed   string
		reviewer bool
	}{
		"no file":             {nil, &Review{Parallel: 5, Rounds: 5, Exchanges: 2}, pushedKey + reviewKey, true},
		"a file without it":   {ptr("WS_BASE_TIMEZONE: UTC\n"), &Review{Parallel: 5, Rounds: 5, Exchanges: 2}, pushedKey + reviewKey, true},
		"an empty document":   {ptr("---\n"), &Review{Parallel: 5, Rounds: 5, Exchanges: 2}, pushedKey + reviewKey, true},
		"a file with a knob":  {ptr("WS_REVIEW: {parallel: 2}\n"), &Review{Parallel: 2, Rounds: 5, Exchanges: 2}, pushedKey, true},
		"a file that is null": {ptr("WS_REVIEW: null\n"), nil, pushedKey, false},
	} {
		files := map[string]string{}
		if tc.file != nil {
			files["review"] = *tc.file
		}
		h := loadedHost(t, host, files)
		g, ok := h.Incus.ReviewGuest()
		review := h.Incus.Guests[1]
		if ok != tc.reviewer || ok && g.Name != ReviewName || !reflect.DeepEqual(review.Review(), tc.review) {
			t.Errorf("%s: reviewer %s, %t, WS_REVIEW %+v; want %+v", name, g.Name, ok, review.Review(), tc.review)
		}
		if review.PushedKeys() != tc.pushed {
			t.Errorf("%s: pushed %q, want %q", name, review.PushedKeys(), tc.pushed)
		}
		own := ""
		if tc.file != nil {
			own = *tc.file
		}
		copied, err := Parse(Pushed([]byte(own), review.PushedKeys()))
		if err != nil || !reflect.DeepEqual(copied.Review, tc.review) {
			t.Errorf("%s: the guest's copy reads WS_REVIEW %+v, %v; want the host's %+v", name, copied.Review, err, tc.review)
		}
	}
}

func TestAnotherGuestTakesNoWSReview(t *testing.T) {
	t.Parallel()
	h := loadedHost(t, "WS_INCUS_GUESTS:\n  - {name: main}\n  - {name: lab}\n"+oneKey, nil)
	if g, ok := h.Incus.ReviewGuest(); ok {
		t.Errorf("ReviewGuest = %s, want none: no guest is named review", g.Name)
	}
	for _, g := range h.Incus.Guests {
		if g.PushedKeys() != pushedKey {
			t.Errorf("%s pushes %q, want the host's WS_KEYS alone", g.Name, g.PushedKeys())
		}
	}
	if v, err := Parse(nil); err != nil || v.Review != nil {
		t.Errorf("a guest's own parse = %+v, %v, want no WS_REVIEW", v.Review, err)
	}
}

// The guest named review takes WS_REVIEW after the VPN's keys, on a host whose VPN is on.
func TestTheReviewKeyFollowsTheVPNsKeys(t *testing.T) {
	t.Parallel()
	host := strings.Replace(vpnHost, "name: build,", "name: review,", 1) + oneKey
	h := loadedHost(t, host, map[string]string{"review": plainBuild})
	want := "WS_VPN_DNS: 10.20.0.53\nWS_VPN_DOMAINS: [example.internal]\n" + pushedKey + reviewKey
	if got := h.Incus.Guests[1].PushedKeys(); got != want {
		t.Errorf("review's keys = %q, want %q", got, want)
	}
}

func ptr(s string) *string { return &s }
