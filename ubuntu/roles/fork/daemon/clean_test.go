package daemon

import (
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// A stopped fork's answer holds where it and the service's stop both postdate Incus's last start.
// A fork that ran or stopped outside, or that no stop checked, is unchecked. So is a copy
// that root made of a fork, whose last start Incus sets to 1970.
func TestStoppedOutsideIsUnchecked(t *testing.T) {
	t.Parallel()
	at := func(h int) time.Time { return born.Add(time.Duration(h) * time.Hour) }
	clean := func(h int) *Guard { return &Guard{At: at(h), Clean: true} }
	for _, c := range []struct {
		name string
		used time.Time
		st   State
		want bool
	}{
		{"stopped by the service", at(1), State{Guard: clean(2), Stopped: at(3)}, true},
		{"started and stopped outside since", at(4), State{Guard: clean(2), Stopped: at(3)}, false},
		{"started outside during its stop's check", at(3), State{Guard: clean(2), Stopped: at(4)}, false},
		{"stopped outside after its check", at(3), State{Guard: clean(4), Stopped: at(2)}, false},
		{"checked, and never stopped by the service", at(1), State{Guard: clean(2)}, false},
		{"checked as it started", at(1), State{Guard: clean(1), Stopped: at(2)}, false},
		{"copied by root with its keys", time.Unix(0, 0), State{Guard: clean(2), Stopped: at(3)}, false},
		{"never checked", at(1), State{Stopped: at(2)}, false},
	} {
		g := kept(Node{State: c.st, LastUsed: c.used})
		if g.Clean != c.want || g.Unchecked == c.want {
			t.Errorf("%s: %+v, want clean %v", c.name, g, c.want)
		}
	}
}

// A start that Incus refuses before the container starts leaves the kept answer, as nothing ran.
// One that fails after it moved Incus's last start, so the answer is unchecked. The service writes
// nothing of either.
func TestAFailedStartSpoilsTheAnswerWhereTheForkRan(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		ran  bool
	}{{"refused before the container starts", false}, {"failed after it started", true}} {
		now := born.Add(time.Hour)
		svc, w := writingHost(t, &now)
		svc.Parts = parts(svc)
		w.fork.ExpandedDevices = addressed("a-2", "10.99.0.50").ExpandedDevices
		w.show()
		w.Results["incus stop --timeout 30 a-2"] = effecttest.Result{}
		if err := svc.Stop(t.Context(), forkOf); err != nil || !keptNow(t, svc).Clean {
			t.Fatalf("%s: Stop = %v, kept %+v, want a clean answer", c.name, err, keptNow(t, svc))
		}
		writes := len(callsWith(w.Calls, "run incus config set "))
		if c.ran {
			w.fork.LastUsed = born.Add(2 * time.Hour)
		}
		w.Results["incus start a-2"] = effecttest.Result{Err: effecttest.ExitError(1)}
		w.After = map[string]map[string]effecttest.Result{"incus start a-2": {listCommand: {Out: instanceList(t, guestA(), w.fork)}}}
		if err := svc.Start(t.Context(), forkOf); err == nil || called(w.Calls, "run incus start a-2") < 0 {
			t.Fatalf("%s: Start = %v, calls %q, want incus start failed", c.name, err, w.Calls)
		}
		if g := keptNow(t, svc); g.Clean == c.ran || g.Unchecked != c.ran {
			t.Errorf("%s: kept = %+v, want unchecked %v", c.name, g, c.ran)
		}
		if n := len(callsWith(w.Calls, "run incus config set ")); n != writes {
			t.Errorf("%s: calls = %q, want no write to the fork", c.name, w.Calls)
		}
	}
}

// Clean reads a stopped fork's kept answer with no command, and a guarded one is not clean.
func TestCleanOfAStoppedFork(t *testing.T) {
	t.Parallel()
	svc, m, n := guardHost(t, "/src")
	n.Status = "Stopped"
	n.LastUsed, n.State.Stopped = born, born.Add(2*time.Hour)
	for _, g := range []*Guard{{At: born.Add(time.Hour), Clean: true}, {At: born.Add(time.Hour)}} {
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
