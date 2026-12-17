package daemon

import (
	"strings"
	"testing"
	"time"
)

// A stopped fork's answer holds where it postdates the last start and the service stopped the fork
// since. A fork that ran or stopped outside, or that no stop checked, is unchecked.
func TestStoppedOutsideIsUnchecked(t *testing.T) {
	t.Parallel()
	at := func(h int) time.Time { return born.Add(time.Duration(h) * time.Hour) }
	clean := &Guard{At: at(2), Clean: true}
	for _, c := range []struct {
		name string
		st   State
		want bool
	}{
		{"stopped by the service", State{Started: at(1), Stopped: at(2), Guard: clean}, true},
		{"started since", State{Started: at(3), Stopped: at(2), Guard: clean}, false},
		{"stopped outside", State{Started: at(1), Guard: clean}, false},
		{"stopped outside after a stop", State{Started: at(3), Stopped: at(2), Guard: &Guard{At: at(4), Clean: true}}, false},
		{"never checked", State{}, false},
	} {
		g := kept(c.st)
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
	if len(m.Calls) != 0 || !strings.Contains(kept(State{}).Fault, "no stop") {
		t.Errorf("calls = %q, want none", m.Calls)
	}
}
