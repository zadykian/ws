package daemon

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

// At the total the checks of a pick run under no lock, so that a slow check holds up no create.
func TestTotalChecksRunOutsideTheLock(t *testing.T) {
	t.Parallel()
	svc, m := createHost(t, Limits{Running: 8, Total: 1, Depth: 3}, guestA(), forkNode("a-1", "a", "Stopped", 900002, 1, ""))
	removable(m, "a-1")
	svc.Clean = func(context.Context, Node) (bool, error) {
		if !svc.inFlight.mu.TryLock() {
			t.Error("Clean ran under inFlight's lock")
			return false, nil
		}
		svc.inFlight.mu.Unlock()
		return true, nil
	}
	if _, err := svc.Create(t.Context(), "a", "", ""); err != nil {
		t.Fatal(err)
	}
}

// Two creates at the total remove two forks, and never one twice. The second runs while the first
// checks its pick, so the first finds its count stale, and picks again from a fresh tree.
func TestTwoCreatesAtOnceTakeTwoForks(t *testing.T) {
	t.Parallel()
	a1, b1 := forkNode("a-1", "a", "Stopped", 900002, 1, ""), forkNode("b-1", "b", "Stopped", 900003, 2, "")
	svc, m := createHost(t, Limits{Running: 8, Total: 2, Depth: 3}, guestA(), guestB(), a1, b1)
	removable(m, "a-1", "b-1")
	m.after = instanceList(t, guestA(), guestB(), b1, forkNode("b-2", "b", "Stopped", 900004, 5, ""))
	var second error
	calls := 0
	svc.Clean = func(context.Context, Node) (bool, error) {
		if calls++; calls == 1 {
			_, second = svc.Create(t.Context(), "b", "", "")
		}
		return true, nil
	}
	if _, err := svc.Create(t.Context(), "a", "", ""); err != nil || second != nil {
		t.Fatalf("Create = %v, the second %v", err, second)
	}
	all := strings.Join(m.Calls, "\n")
	if strings.Count(all, "incus delete --force a-1") != 1 || strings.Count(all, "incus delete --force b-1") != 1 || len(m.copies) != 2 {
		t.Errorf("calls = %q, want a-1 and b-1 removed once each, and two copies", m.Calls)
	}
	if c := &svc.inFlight; c.pending != 0 || len(c.removing) != 0 || len(c.sources) != 0 || len(c.ids) != 0 {
		t.Errorf("inFlight holds %+v after both ended", c)
	}
}

// A create picks neither a fork that a removal holds nor one that another create copies.
func TestCreateSkipsTheForksInFlight(t *testing.T) {
	t.Parallel()
	svc, m := createHost(t, Limits{Running: 8, Total: 1, Depth: 3}, guestA(), guestB(),
		forkNode("a-1", "a", "Stopped", 900002, 1, "fix"), forkNode("b-1", "b", "Stopped", 900003, 2, ""))
	svc.Clean = func(context.Context, Node) (bool, error) { return true, nil }
	svc.inFlight.removing = map[string]bool{"a-1": true}
	svc.inFlight.sources = map[string]int{"b-1": 1}
	_, err := svc.Create(t.Context(), "a", "", "")
	if f := failIn(err); f.Code != "total" || len(m.copies) != 0 {
		t.Errorf("Create = %v, copies %q, want the total refused, as no fork is free", err, m.copies)
	}
}

// The label of a fork being removed refuses a create until the removal ends: one that fails keeps
// the fork, and a new fork would then share its label.
func TestCreateWithTheLabelOfAForkBeingRemovedIsRefused(t *testing.T) {
	t.Parallel()
	svc, m := createHost(t, roomy, guestA(), forkNode("a-1", "a", "Stopped", 900002, 1, "fix"))
	svc.inFlight.removing = map[string]bool{"a-1": true}
	if _, err := svc.Create(t.Context(), "a", "fix", ""); failIn(err).Code != "busy" || len(m.copies) != 0 {
		t.Errorf("Create = %v, copies %q, want busy and none", err, m.copies)
	}
}

// A pick that gains a fork as its checks run is kept, as its removal would leave that fork with no
// parent.
func TestCreateKeepsAPickThatGainedAFork(t *testing.T) {
	t.Parallel()
	a1, b1 := forkNode("a-1", "a", "Stopped", 900002, 1, ""), forkNode("b-1", "b", "Stopped", 900003, 2, "")
	svc, m := createHost(t, Limits{Running: 8, Total: 2, Depth: 3}, guestA(), guestB(), a1, b1)
	removable(m, "a-1", "b-1")
	m.after = instanceList(t, guestA(), guestB(), a1, forkNode("a-1-1", "a-1", "Stopped", 900004, 5, ""))
	var second error
	calls := 0
	svc.Clean = func(_ context.Context, n Node) (bool, error) {
		if calls++; calls == 1 {
			_, second = svc.Create(t.Context(), "a-1", "", "")
		}
		return n.Name != "a-1-1", nil
	}
	_, err := svc.Create(t.Context(), "a", "", "")
	if second != nil || failIn(err).Code != "total" || slices.Contains(m.Calls, "run incus delete --force a-1") {
		t.Errorf("Create = %v, the second %v, calls %q, want a-1 kept with its fork and the total refused", err, second, m.Calls)
	}
}

// A create from a fork that another create picked to make room is refused, and copies nothing, as
// that removal holds no lock of the fork's children.
func TestCreateFromAForkBeingRemovedIsRefused(t *testing.T) {
	t.Parallel()
	svc, m := createHost(t, roomy, guestA(), forkNode("a-1", "a", "Stopped", 900002, 1, ""))
	svc.inFlight.removing = map[string]bool{"a-1": true}
	if _, err := svc.Create(t.Context(), "a-1", "", ""); failIn(err).Code != "busy" || len(m.copies) != 0 {
		t.Errorf("Create = %v, copies %q, want busy and none", err, m.copies)
	}
}

// With the service's own Clean, a create at the total removes the oldest fork that its stop found
// clean. It keeps an older one that the guard has not checked.
func TestCreateAtTotalRemovesTheOldestClean(t *testing.T) {
	t.Parallel()
	old, clean := forkNode("a-1", "a", "Stopped", 900002, 1, ""), forkNode("a-2", "a", "Stopped", 900003, 2, "")
	clean.LastUsed, clean.Config[KeyStopped] = time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC), "2026-12-03T11:00:00Z"
	clean.Config[KeyGuard] = `{"at":"2026-12-03T10:59:00Z","clean":true}`
	svc, m := createHost(t, Limits{Running: 8, Total: 2, Depth: 3}, guestA(), old, clean)
	svc.Clean = svc.clean
	removable(m, "a-2")
	if _, err := svc.Create(t.Context(), "a", "", ""); err != nil {
		t.Fatal(err)
	}
	if called(m.Calls, "run incus delete --force a-1") >= 0 || called(m.Calls, "run incus delete --force a-2") < 0 {
		t.Errorf("calls = %q, want a-2 removed and a-1 kept", m.Calls)
	}
}

// A clean fork may hold work where it ran since, by a start outside that the service missed. A
// create at the total keeps it, and is refused.
func TestCreateAtTotalKeepsAForkStartedOutside(t *testing.T) {
	t.Parallel()
	outside := checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true)
	outside.LastUsed = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	svc, m := createHost(t, Limits{Running: 8, Total: 1, Depth: 3}, guestA(), outside)
	svc.Clean = svc.clean
	removable(m, "a-1")
	if _, err := svc.Create(t.Context(), "a", "", ""); failIn(err).Code != "total" || len(deletes(m.Calls)) > 0 {
		t.Errorf("Create = %v, deleted %q, want a refusal and a-1 kept", err, deletes(m.Calls))
	}
}

// A pick that runs a command costs no check of its work, which runs git in it.
func TestTotalAsksBusyBeforeClean(t *testing.T) {
	t.Parallel()
	svc, _ := createHost(t, Limits{Running: 8, Total: 1, Depth: 3}, guestA(), forkNode("a-1", "a", "Stopped", 900002, 1, ""))
	svc.Busy = func(context.Context, Node) (bool, error) { return true, nil }
	svc.Clean = func(context.Context, Node) (bool, error) {
		t.Error("Clean ran on a busy fork")
		return true, nil
	}
	if _, err := svc.Create(t.Context(), "a", "", ""); failIn(err).Code != "total" {
		t.Errorf("Create = %v, want the total refused", err)
	}
}

// An exec that enters the pick between its checks and its mark keeps it: the create checks it again
// under the fork's lock, and removes none.
func TestCreateChecksItsPickAgain(t *testing.T) {
	t.Parallel()
	svc, m := createHost(t, Limits{Running: 8, Total: 1, Depth: 3}, guestA(), forkNode("a-1", "a", "Stopped", 900002, 1, ""))
	removable(m, "a-1")
	svc.Clean = func(context.Context, Node) (bool, error) { return true, nil }
	asked := 0
	svc.Busy = func(context.Context, Node) (bool, error) {
		asked++
		return asked > 1, nil
	}
	if _, err := svc.Create(t.Context(), "a", "", ""); failIn(err).Code != "total" || called(m.Calls, "run incus delete") >= 0 {
		t.Errorf("Create = %v, calls %q, want a refusal and a-1 kept", err, m.Calls)
	}
}

// An exec may come during the pick's last guard check, which may take minutes, and wait on the
// fork's lock. The create then keeps the pick and is refused, so that the exec finds its fork.
func TestCreateKeepsAPickThatAnExecEnteredDuringItsCheck(t *testing.T) {
	t.Parallel()
	svc, m := createHost(t, Limits{Running: 8, Total: 1, Depth: 3}, guestA(), forkNode("a-1", "a", "Stopped", 900002, 1, ""))
	removable(m, "a-1")
	checks := 0
	svc.Clean = func(context.Context, Node) (bool, error) {
		if checks++; checks == 2 {
			t.Cleanup(svc.execs.enter("a-1"))
		}
		return true, nil
	}
	if _, err := svc.Create(t.Context(), "a", "", ""); failIn(err).Code != "total" || called(m.Calls, "run incus delete") >= 0 {
		t.Errorf("Create = %v, calls %q, want a refusal and a-1 kept", err, m.Calls)
	}
}
