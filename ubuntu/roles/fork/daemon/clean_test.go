package daemon

import (
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// A stopped fork's answer holds where it postdates the last start, by the service's stamp and by
// Incus's own time, and the service stopped the fork since. A fork that ran or stopped outside, or
// that no stop checked, is unchecked.
func TestStoppedOutsideIsUnchecked(t *testing.T) {
	t.Parallel()
	at := func(h int) time.Time { return born.Add(time.Duration(h) * time.Hour) }
	clean := &Guard{At: at(2), Clean: true}
	for _, c := range []struct {
		name string
		st   State
		used time.Time
		want bool
	}{
		{"stopped by the service", State{Started: at(1), Stopped: at(2), Guard: clean}, at(1), true},
		{"started since", State{Started: at(3), Stopped: at(2), Guard: clean}, at(3), false},
		{"started since with no stamp", State{Started: at(1), Stopped: at(2), Guard: clean}, at(3), false},
		{"stopped outside", State{Started: at(1), Guard: clean}, at(1), false},
		{"stopped outside after a stop", State{Started: at(3), Stopped: at(2), Guard: &Guard{At: at(4), Clean: true}}, at(3), false},
		{"never checked", State{}, time.Time{}, false},
	} {
		g := kept(Node{State: c.st, LastUsed: c.used})
		if g.Clean != c.want || g.Unchecked == c.want {
			t.Errorf("%s: %+v, want clean %v", c.name, g, c.want)
		}
	}
}

// Clean reads a stopped fork's kept answer with no command, and a guarded one is not clean.
func TestCleanOfAStoppedFork(t *testing.T) {
	t.Parallel()
	svc, m, n := guardHost(t, "/src")
	n.Status = "Stopped"
	n.State.Started, n.State.Stopped = born, born.Add(time.Hour)
	for _, g := range []*Guard{{At: born, Clean: true}, {At: born}} {
		n.State.Guard = g
		if ok, err := svc.Clean(t.Context(), n); ok != g.Clean || err != nil {
			t.Errorf("Clean of %+v = %v, %v", g, ok, err)
		}
	}
	if len(m.Calls) != 0 || !strings.Contains(kept(Node{}).Fault, "no stop") {
		t.Errorf("calls = %q, want none", m.Calls)
	}
}

// A removal trusts no clean answer of a fork that ran outside the service since. It starts the fork
// to check it, and keeps it where that start fails, as it does here.
func TestRemoveKeepsAForkStartedOutside(t *testing.T) {
	t.Parallel()
	outside := checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true)
	outside.LastUsed = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	svc, m := removeHost(t, outside)
	_, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1"})
	if called(m.Calls, "run incus start a-1") < 0 || failIn(err).Code != "guarded" || len(deletes(m.Calls)) > 0 {
		t.Errorf("RemoveForks = %v, calls %q, want a-1 started to be checked, and kept", err, m.Calls)
	}
}
