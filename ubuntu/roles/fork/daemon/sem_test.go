package daemon

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// semsOf returns semaphores of the counts, on a clock that stands still.
func semsOf(counts map[string]int) *Semaphores {
	s := newSemaphores(func() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC) })
	s.SetCounts(counts)
	return s
}

// enter puts caller in the line of name, which WS_FORKS_SEMAPHORES holds.
func enter(t *testing.T, s *Semaphores, name, caller string) *Lease {
	l, err := s.Enter(name, caller)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// holds reports whether the lease holds its slot, as its Wait finds at once.
func holds(s *Semaphores, l *Lease) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	return s.Wait(ctx, l, func(string) {}) == nil
}

func callers(hs []wire.Holder) []string {
	out := []string{}
	for _, h := range hs {
		out = append(out, h.Caller)
	}
	return out
}

func TestSemGrantsInArrivalOrder(t *testing.T) {
	t.Parallel()
	s := semsOf(map[string]int{"itest": 1})
	a, b, c := enter(t, s, "itest", "a"), enter(t, s, "itest", "b"), enter(t, s, "itest", "c")
	if !holds(s, a) || holds(s, b) || holds(s, c) {
		t.Fatal("the first caller does not hold alone")
	}
	a.Release()
	if !holds(s, b) || holds(s, c) {
		t.Fatal("the slot did not go to the second in line")
	}
	b.Release()
	if !holds(s, c) {
		t.Fatal("the slot did not go to the third")
	}
}

func TestSemCountBoundsHolders(t *testing.T) {
	t.Parallel()
	s := semsOf(map[string]int{"itest": 2})
	a, b, c := enter(t, s, "itest", "a"), enter(t, s, "itest", "b"), enter(t, s, "itest", "c")
	if !holds(s, a) || !holds(s, b) || holds(s, c) {
		t.Fatal("a count of 2 does not hold two callers and keep the third waiting")
	}
}

func TestSemWaiterThatLeavesLosesItsPlace(t *testing.T) {
	t.Parallel()
	s := semsOf(map[string]int{"itest": 1})
	a, b, c := enter(t, s, "itest", "a"), enter(t, s, "itest", "b"), enter(t, s, "itest", "c")
	b.Release()
	b.Release()
	a.Release()
	if !holds(s, c) || holds(s, b) {
		t.Fatal("the slot went to a waiter that left")
	}
}

func TestSemUnknownNameFailsAndHoldsNothing(t *testing.T) {
	t.Parallel()
	s := semsOf(map[string]int{"itest": 1})
	var f wire.Fail
	if _, err := s.Enter("itset", "a"); !errors.As(err, &f) || f.Code != "sem-unknown" || f.Exit != 70 {
		t.Fatalf("Enter = %v, want sem-unknown with exit 70", err)
	}
	if got := s.List(); len(got) != 1 || len(got[0].Holders)+len(got[0].Waiters) != 0 {
		t.Errorf("List = %+v, want itest alone, free", got)
	}
}

// A caller that holds a name and asks for it again waits behind itself.
func TestSemIsNotReentrant(t *testing.T) {
	t.Parallel()
	s := semsOf(map[string]int{"itest": 1})
	first, again := enter(t, s, "itest", "a"), enter(t, s, "itest", "a")
	if !holds(s, first) || holds(s, again) {
		t.Fatal("a second lease of the same caller took a slot that it holds")
	}
}

// A lowered count keeps its holders, and the next waiter waits until they fall below it.
func TestSemReloadHoldsForLaterLeases(t *testing.T) {
	t.Parallel()
	s := semsOf(map[string]int{"itest": 2})
	a, b, c := enter(t, s, "itest", "a"), enter(t, s, "itest", "b"), enter(t, s, "itest", "c")
	s.SetCounts(map[string]int{"itest": 1})
	if !holds(s, a) || !holds(s, b) {
		t.Fatal("a lowered count took a slot back")
	}
	a.Release()
	if holds(s, c) {
		t.Fatal("a slot went past the lowered count")
	}
	b.Release()
	if !holds(s, c) {
		t.Fatal("the waiter did not take the slot once the holders fell below the count")
	}
	s.SetCounts(map[string]int{"itest": 3})
	d, e := enter(t, s, "itest", "d"), enter(t, s, "itest", "e")
	if !holds(s, d) || !holds(s, e) {
		t.Error("a raised count grants no slot")
	}
}

// A name that a reload drops keeps its holders until they end. Its waiters fail as for a name
// unknown, and so does a new caller.
func TestSemReloadDropsAName(t *testing.T) {
	t.Parallel()
	s := semsOf(map[string]int{"itest": 1, "build": 1})
	a, b := enter(t, s, "itest", "a"), enter(t, s, "itest", "b")
	s.SetCounts(map[string]int{"build": 1})
	var f wire.Fail
	if err := s.Wait(t.Context(), b, func(string) {}); !errors.As(err, &f) || f.Code != "sem-unknown" {
		t.Errorf("the waiter's Wait = %v, want sem-unknown", err)
	}
	if !holds(s, a) {
		t.Error("the holder lost its slot")
	}
	if _, err := s.Enter("itest", "c"); !errors.As(err, &f) || f.Code != "sem-unknown" {
		t.Errorf("Enter = %v, want sem-unknown", err)
	}
	if got := s.List(); len(got) != 1 || got[0].Name != "build" {
		t.Errorf("List = %+v, want build alone", got)
	}
	b.Release()
	a.Release()
	if _, ok := s.byName["itest"]; ok {
		t.Error("the dropped name stays once its last holder ended")
	}
}

// A waiter is told whom it waits for, and again each time its place changes.
func TestSemNotesWhileWaiting(t *testing.T) {
	t.Parallel()
	s := semsOf(map[string]int{"itest": 1})
	a, b, c := enter(t, s, "itest", "ci"), enter(t, s, "itest", "ci-1"), enter(t, s, "itest", "ci-2")
	var mu sync.Mutex
	var notes []string
	noted := make(chan struct{}, 8)
	done := make(chan error, 1)
	go func() {
		done <- s.Wait(t.Context(), c, func(line string) {
			mu.Lock()
			notes = append(notes, line)
			mu.Unlock()
			noted <- struct{}{}
		})
	}()
	<-noted
	a.Release()
	<-noted
	b.Release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	want := []string{"waiting for itest: held by ci; 1 ahead", "waiting for itest: held by ci-1"}
	if !slices.Equal(notes, want) {
		t.Errorf("notes = %q, want %q", notes, want)
	}
}

// A lease that a release granted between its Enter and its Wait still notes its place in the line,
// and one that Enter granted notes nothing.
func TestSemNotesTheLineOfAWaitGrantedEarly(t *testing.T) {
	t.Parallel()
	s := semsOf(map[string]int{"itest": 1})
	a, b := enter(t, s, "itest", "ci"), enter(t, s, "itest", "ci-1")
	waited := func(l *Lease) []string {
		var notes []string
		if err := s.Wait(t.Context(), l, func(line string) { notes = append(notes, line) }); err != nil {
			t.Fatal(err)
		}
		return notes
	}
	if notes := waited(a); notes != nil {
		t.Errorf("the first caller's notes = %q, want none", notes)
	}
	a.Release()
	if notes, want := waited(b), []string{"waiting for itest: held by ci"}; !slices.Equal(notes, want) {
		t.Errorf("the second caller's notes = %q, want %q", notes, want)
	}
}

func TestSemListShowsHoldersAndWaiters(t *testing.T) {
	t.Parallel()
	s := semsOf(map[string]int{"itest": 1, "build": 4})
	enter(t, s, "itest", "ci")
	enter(t, s, "itest", "ci-1")
	enter(t, s, "build", "ci-1")
	got := s.List()
	if len(got) != 2 || got[0].Name != "build" || got[0].Count != 4 || got[1].Name != "itest" || got[1].Count != 1 {
		t.Fatalf("List = %+v, want build and itest with their counts", got)
	}
	if h, w := callers(got[1].Holders), callers(got[1].Waiters); !slices.Equal(h, []string{"ci"}) || !slices.Equal(w, []string{"ci-1"}) {
		t.Errorf("itest holders %v, waiters %v", h, w)
	}
	if h := callers(got[0].Holders); !slices.Equal(h, []string{"ci-1"}) || got[0].Holders[0].Since.IsZero() {
		t.Errorf("build holders %+v", got[0].Holders)
	}
}

// A change of one name leaves the waiters of another asleep. A holder renamed behind the
// semaphores' back shows in a waiter's note only where a change wakes it.
func TestSemChangeWakesItsNameAlone(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := semsOf(map[string]int{"itest": 1, "build": 1})
		h, w := enter(t, s, "itest", "ci"), enter(t, s, "itest", "ci-1")
		var notes []string
		go func() { _ = s.Wait(t.Context(), w, func(line string) { notes = append(notes, line) }) }()
		// The waiter notes its place before it looks at the line, so a note does not say that it sleeps.
		synctest.Wait()
		h.caller = "ci-2"
		enter(t, s, "build", "ci").Release()
		synctest.Wait()
		want := []string{"waiting for itest: held by ci"}
		if !slices.Equal(notes, want) {
			t.Errorf("notes after a change of build = %q, want %q", notes, want)
		}
		enter(t, s, "itest", "ci-3")
		synctest.Wait()
		if want = append(want, "waiting for itest: held by ci-2"); !slices.Equal(notes, want) {
			t.Errorf("notes after a change of itest = %q, want %q", notes, want)
		}
	})
}
