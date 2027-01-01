package daemon

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// A call listens to its round from the round's start, though it reads no note until the round
// ends. So does a call that joins the round that waits.
func TestReviewCallListensFromItsRoundsStart(t *testing.T) {
	t.Parallel()
	release, ended := make(chan struct{}), make(chan bool, 2)
	h, r := reviewHost(t, Review{Guest: "b", Parallel: 2}, waiting(release, ended))
	join := func() (*flight, chan string) {
		f, notes, err := h.svc.joinFlight(pr7, "b")
		if err != nil {
			t.Fatal(err)
		}
		return f, notes
	}
	running, heardRunning := join()
	<-r.execs
	next, heardNext := join()
	release <- struct{}{}
	<-r.execs
	release <- struct{}{}
	for _, c := range []struct {
		name  string
		f     *flight
		notes chan string
	}{{"running", running, heardRunning}, {"waiting", next, heardNext}} {
		<-c.f.done
		var got []string
		for len(c.notes) > 0 {
			got = append(got, <-c.notes)
		}
		if !slices.Contains(got, "round of acme/ws#7: in b-1") {
			t.Errorf("the %s round's notes %q lack its fork's", c.name, got)
		}
	}
}

// A round counts as an exec while it waits on its fork's lock, so that an idle sweep whose guard
// ran meanwhile keeps the fork.
func TestReviewDuringTheIdleGuardKeepsTheFork(t *testing.T) {
	t.Parallel()
	h, _ := reviewHost(t, Review{Guest: "b", Parallel: 1}, played("posted\n", "", 0))
	checking, proceed, swept := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	h.svc.Busy = func(context.Context, Node) (bool, error) { return false, nil }
	h.m.Streamers = map[string]effecttest.Streamer{
		searchLine("b-1", idleBorn): func(context.Context, effect.StreamSpec) (int, error) {
			close(checking)
			<-proceed
			return 0, nil
		},
	}
	h.svc.idle.touch("b-1", time.Now().Add(-time.Hour))
	go func() { swept <- h.svc.idleOut(t.Context(), "b-1", time.Minute) }()
	<-checking
	var once sync.Once
	release := func() { once.Do(func() { close(proceed) }) }
	t.Cleanup(func() {
		release()
		if err := <-swept; err != nil {
			t.Errorf("the idle sweep: %v", err)
		}
	})
	reply := make(chan wire.ReviewReply, 1)
	go func() { reply <- reviewReply(t, reviewCall(t, h.sock("a"), "acme/ws#7")) }()
	waitUntil(t, func() bool { return h.svc.OpenExecs("b-1") > 0 })
	release()
	if got := <-reply; got.Exit != 0 || got.Out != "posted\n" {
		t.Errorf("reply %+v", got)
	}
	if got := slices.Concat(deletes(h.m.Calls), stops(h.m.Calls)); len(got) != 0 {
		t.Errorf("deletes and stops = %q, want b-1 kept for its round", got)
	}
}

// A decrypt that fails answers 69 with its exit status alone: systemd-creds's output may hold the
// token.
func TestReviewDecryptFailsWithItsStatusAlone(t *testing.T) {
	t.Parallel()
	h, r := reviewHost(t, Review{Guest: "b", Parallel: 1}, played("posted\n", "", 0))
	h.m.Results["systemd-creds decrypt --name="+handles.ReviewToken+" --newline=no "+reviewToken+" -"] = effecttest.Result{
		Out: []byte("partial " + roundToken), Err: effecttest.ExitError(1)}
	frames := reviewCall(t, h.sock("a"), "acme/ws#7")
	var f wire.Fail
	if last := frames[len(frames)-1]; last.Type != wire.TypeFail || wire.Decode(last.Payload, &f) != nil {
		t.Fatalf("frames %q end in no fail", frames)
	}
	if f.Code != "no-token" || f.Exit != wire.ExitUnavailable || !strings.HasSuffix(f.Message, ": exit status 1") {
		t.Errorf("fail %+v", f)
	}
	for _, fr := range frames {
		if strings.Contains(string(fr.Payload), roundToken) {
			t.Errorf("a frame holds the decrypt's output: %s", fr.Payload)
		}
	}
	if len(r.execs) != 0 {
		t.Error("a round ran with no token")
	}
}

// A reload that drops the reviewer refuses the rounds that wait in line, and the one that runs
// ends as it would.
func TestReviewReloadWithNoReviewerRefusesTheWaiting(t *testing.T) {
	t.Parallel()
	release, ended := make(chan struct{}), make(chan bool, 2)
	h, r := reviewHost(t, Review{Guest: "b", Parallel: 1}, waiting(release, ended))
	first := make(chan wire.ReviewReply, 1)
	go func() { first <- reviewReply(t, reviewCall(t, h.sock("a"), "acme/ws#7")) }()
	<-r.execs
	second := make(chan []wire.Frame, 1)
	go func() { second <- reviewCall(t, h.sock("a"), "acme/ws#8") }()
	waitUntil(t, func() bool { return len(h.svc.rounds.List()[0].Waiters) == 1 })
	h.svc.Load = limitsOf(Limits{Running: 8, Total: 16, Depth: 3, Idle: time.Minute, Keep: time.Hour})
	if _, err := h.svc.Reload(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	frames := <-second
	var f wire.Fail
	if last := frames[len(frames)-1]; last.Type != wire.TypeFail || wire.Decode(last.Payload, &f) != nil || f.Code != "no-review" || f.Exit != wire.ExitUnavailable {
		t.Errorf("second: frames %q, fail %+v", frames, f)
	}
	release <- struct{}{}
	if got := <-first; got.Exit != 0 || got.Out != "posted\n" {
		t.Errorf("first: reply %+v", got)
	}
	if len(r.execs) != 0 {
		t.Error("the refused round ran")
	}
}

// A line past the cap is cut there, and the rest of it dropped, whatever the writes' sizes.
func TestLinesCutALongLine(t *testing.T) {
	t.Parallel()
	var notes []string
	l := &lines{note: func(s string) { notes = append(notes, s) }}
	text := strings.Repeat("a", 100<<10) + "\nnext\ntail"
	for chunk := range slices.Chunk([]byte(text), 32<<10) {
		_, _ = l.Write(chunk)
	}
	l.flush()
	if len(notes) != 3 || notes[0] != strings.Repeat("a", lineCap) || notes[1] != "next" || notes[2] != "tail" {
		lengths := []int{}
		for _, n := range notes {
			lengths = append(lengths, len(n))
		}
		t.Errorf("notes of lengths %v, want %d, 4 and 4", lengths, lineCap)
	}
}
