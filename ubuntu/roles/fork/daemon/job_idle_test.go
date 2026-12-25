package daemon

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// idleT0 is the time of an idle host's first sweep.
var idleT0 = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

// idleHost is a service over guest a and its running forks, with an idle of 10 minutes. a-1 is
// clean, a-2 holds work, and a-3 is clean but the parent of a-3-1. Busy reports the names in busy.
type idleHost struct {
	svc  *Service
	m    *copying
	now  time.Time
	busy map[string]error
	logs []string
}

func newIdleHost(t *testing.T) *idleHost {
	forks := []Instance{forkNode("a-1", "a", "Running", 900002, 1, ""), forkNode("a-2", "a", "Running", 900003, 1, ""),
		forkNode("a-3", "a", "Running", 900004, 1, ""), forkNode("a-3-1", "a-3", "Stopped", 900005, 2, "")}
	svc, m := removeHost(t, forks...)
	processes(m.Machine, forks...)
	h := &idleHost{svc: svc, m: m, now: idleT0, busy: map[string]error{}}
	svc.limits.Idle = 10 * time.Minute
	svc.Now = func() time.Time { return h.now }
	svc.Log = func(l string) { h.logs = append(h.logs, l) }
	svc.Busy = func(_ context.Context, n Node) (bool, error) {
		err, ok := h.busy[n.Name]
		return ok, err
	}
	svc.Clean = func(_ context.Context, n Node) (bool, error) { return n.Name != "a-2", nil }
	for _, name := range []string{"a-1", "a-2", "a-3"} {
		m.Results["incus stop --timeout 30 "+name] = effecttest.Result{}
	}
	return h
}

// sweepAt runs a sweep at d past idleT0.
func (h *idleHost) sweepAt(t *testing.T, d time.Duration) {
	h.now = idleT0.Add(d)
	h.svc.sweep(t.Context())
}

// stops returns the forks that Incus stopped, in their order.
func stops(calls []string) []string { return callsWith(calls, "run incus stop --timeout 30 ") }

func TestSweepBounds(t *testing.T) {
	t.Parallel()
	for idle, want := range map[time.Duration]time.Duration{
		time.Minute: 15 * time.Second, 40 * time.Second: 10 * time.Second, 10 * time.Second: 5 * time.Second, time.Hour: time.Minute,
	} {
		if got := sweepEvery(idle); got != want {
			t.Errorf("sweepEvery(%s) = %s, want %s", idle, got, want)
		}
	}
}

// A fork that the service has not seen run counts its idle from the first sweep, so that a restart
// gives each fork a full idle again.
func TestRestartGivesAFullIdle(t *testing.T) {
	t.Parallel()
	h := newIdleHost(t)
	h.sweepAt(t, 0)
	h.sweepAt(t, 10*time.Minute)
	if len(stops(h.m.Calls)) != 0 {
		t.Fatalf("calls = %q, want none within the idle", h.m.Calls)
	}
	h.sweepAt(t, 10*time.Minute+time.Second)
	if got := stops(h.m.Calls); len(got) != 3 {
		t.Errorf("stops = %q, want each fork past its idle", got)
	}
}

// An idle in seconds holds to the second, as WS_FORKS takes 40s.
func TestIdleInSeconds(t *testing.T) {
	t.Parallel()
	h := newIdleHost(t)
	h.svc.limits.Idle = 40 * time.Second
	h.sweepAt(t, 0)
	h.sweepAt(t, 40*time.Second)
	if len(stops(h.m.Calls)) != 0 {
		t.Fatalf("calls = %q, want none within the idle", h.m.Calls)
	}
	h.sweepAt(t, 41*time.Second)
	if got := stops(h.m.Calls); len(got) != 3 {
		t.Errorf("stops = %q, want each fork past its idle", got)
	}
}

// A clean fork with no forks of its own sits idle, so the sweep removes it.
func TestIdleCleanForkIsRemoved(t *testing.T) {
	t.Parallel()
	h := newIdleHost(t)
	h.sweepAt(t, 0)
	h.sweepAt(t, time.Hour)
	if got := deletes(h.m.Calls); !slices.Equal(got, []string{"a-1"}) {
		t.Errorf("deletes = %q, want a-1 alone", got)
	}
	if !slices.ContainsFunc(h.logs, func(l string) bool { return strings.Contains(l, "removed a-1") }) {
		t.Errorf("logs = %q, want a-1's removal", h.logs)
	}
}

// A fork that holds work, or forks of its own, is stopped and stays.
func TestIdleDirtyForkIsStopped(t *testing.T) {
	t.Parallel()
	h := newIdleHost(t)
	h.sweepAt(t, 0)
	h.sweepAt(t, time.Hour)
	if got := stops(h.m.Calls); !slices.Contains(got, "a-2") || !slices.Contains(got, "a-3") {
		t.Errorf("stops = %q, want a-2 and a-3", got)
	}
	if got := deletes(h.m.Calls); slices.Contains(got, "a-2") || slices.Contains(got, "a-3") {
		t.Errorf("deletes = %q, want a-2 and a-3 kept", got)
	}
}

// A command that still runs, a detached one too, keeps the fork up and starts its idle again. A
// Busy that fails counts as one.
func TestDetachedScopeKeepsItUp(t *testing.T) {
	t.Parallel()
	h := newIdleHost(t)
	h.busy["a-1"], h.busy["a-2"] = nil, errors.New("no answer")
	listsAfter(h.m, "incus stop --timeout 30 a-3", instanceList(t, guestA(), forkNode("a-1", "a", "Running", 900002, 1, ""),
		forkNode("a-2", "a", "Running", 900003, 1, ""), forkNode("a-3", "a", "Stopped", 900004, 1, ""), forkNode("a-3-1", "a-3", "Stopped", 900005, 2, "")))
	h.sweepAt(t, 0)
	h.sweepAt(t, time.Hour)
	if got := stops(h.m.Calls); !slices.Equal(got, []string{"a-3"}) {
		t.Fatalf("stops = %q, want a-3 alone", got)
	}
	clear(h.busy)
	h.sweepAt(t, time.Hour+time.Minute)
	h.sweepAt(t, time.Hour+10*time.Minute+time.Second)
	if got := stops(h.m.Calls); !slices.Equal(got, []string{"a-3", "a-2", "a-1"}) {
		t.Errorf("stops = %q, want a-1 and a-2 an idle after their last command", got)
	}
}

// An exec's end starts the fork's idle again, as its command ran up to then.
func TestOpenExecKeepsItUp(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	at := time.Date(2026, 12, 5, 13, 0, 0, 0, time.UTC)
	end := at.Add(3 * time.Hour)
	h, _ := execHost(t, 8, func(context.Context, []string, effect.StreamSpec) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		at = end
		return 0, nil
	})
	h.svc.Now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return at
	}
	execCall(t, h.sock("a"), wire.ExecRequest{Name: "a-1", Argv: []string{"true"}})
	if last, ok := h.svc.idle.since("a-1"); !ok || !last.Equal(end) {
		t.Errorf("a-1's idle runs from %v, %v, want the exec's end, %v", last, ok, end)
	}
}

// A command that ends between two sweeps starts the idle from the last sweep that found it, not
// from the fork's start.
func TestIdleCountsFromTheLastLiveCommand(t *testing.T) {
	t.Parallel()
	h := newIdleHost(t)
	h.busy["a-1"] = nil
	h.sweepAt(t, 0)
	h.sweepAt(t, 5*time.Minute)
	h.sweepAt(t, 9*time.Minute)
	clear(h.busy)
	h.sweepAt(t, 11*time.Minute)
	if got := deletes(h.m.Calls); slices.Contains(got, "a-1") {
		t.Fatalf("deletes = %q, want a-1 kept within an idle of its command's last sweep", got)
	}
	h.sweepAt(t, 19*time.Minute+time.Second)
	if got := deletes(h.m.Calls); !slices.Contains(got, "a-1") {
		t.Errorf("deletes = %q, want a-1 an idle past its command", got)
	}
}

// A sweep cut by the service's end during incus stop still keeps the stop's answer, so that the
// prune finds the fork checked.
func TestIdleStopOutlivesTheService(t *testing.T) {
	t.Parallel()
	h := newIdleHost(t)
	h.sweepAt(t, 0)
	ctx, cancel := context.WithCancel(t.Context())
	h.svc.M = &cutting{copying: h.m, cancel: cancel}
	h.now = idleT0.Add(time.Hour)
	h.svc.sweep(ctx)
	if called(h.m.Calls, "run "+stopWrite("a-3", h.now)) < 0 {
		t.Errorf("calls = %q, want a-3's stop written", h.m.Calls)
	}
}

// A fork whose stop fails leaves the sweep to go on with the rest, and the journal says why.
func TestOneForksFailureLeavesTheSweep(t *testing.T) {
	t.Parallel()
	h := newIdleHost(t)
	h.m.Results["incus stop --timeout 30 a-3"] = effecttest.Result{Err: effecttest.ExitError(1)}
	h.sweepAt(t, 0)
	h.sweepAt(t, time.Hour)
	if got := stops(h.m.Calls); !slices.Contains(got, "a-2") {
		t.Errorf("stops = %q, want a-2's after a-3 failed", got)
	}
	if !slices.ContainsFunc(h.logs, func(l string) bool { return strings.Contains(l, "a-3") && strings.Contains(l, "exit") }) {
		t.Errorf("logs = %q, want a-3's failure", h.logs)
	}
}

// An idle of 0 sweeps nothing.
func TestNoIdleNoSweep(t *testing.T) {
	t.Parallel()
	h := newIdleHost(t)
	h.svc.limits.Idle = 0
	h.sweepAt(t, 0)
	h.sweepAt(t, 24*time.Hour)
	if len(h.m.Calls) != 0 {
		t.Errorf("calls = %q, want none", h.m.Calls)
	}
}

// An exec that comes during the guard's check, which may take minutes, keeps its fork running and
// whole.
func TestExecDuringTheCheckKeepsIt(t *testing.T) {
	t.Parallel()
	h := newIdleHost(t)
	h.busy["a-3"] = nil
	clean := h.svc.Clean
	h.svc.Clean = func(ctx context.Context, n Node) (bool, error) {
		t.Cleanup(h.svc.execs.enter(n.Name))
		return clean(ctx, n)
	}
	h.sweepAt(t, 0)
	h.sweepAt(t, time.Hour)
	if got := slices.Concat(deletes(h.m.Calls), stops(h.m.Calls)); len(got) != 0 {
		t.Errorf("deletes and stops = %q, want a-1 and a-2 kept for their execs", got)
	}
}

// stopping runs during as Incus stops the fork, so that a test acts while the stop runs.
type stopping struct {
	*copying
	fork   string
	during func()
}

func (c *stopping) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if name == "incus" && slices.Equal(args, []string{"stop", "--timeout", "30", c.fork}) {
		c.during()
	}
	return c.copying.Run(ctx, name, args...)
}

// A parent's idle stop holds its own locks alone, so that an exec or a create in a child goes on.
func TestIdleStopLeavesTheChildFree(t *testing.T) {
	t.Parallel()
	h := newIdleHost(t)
	h.busy["a-1"], h.busy["a-2"] = nil, nil
	held := []string{}
	h.svc.M = &stopping{copying: h.m, fork: "a-3", during: func() {
		for what, k := range map[string]*keyedLock{"fork": &h.svc.forkLocks, "child": &h.svc.childLocks} {
			k.mu.Lock()
			if k.names["a-3-1"] != nil {
				held = append(held, what)
			}
			k.mu.Unlock()
		}
	}}
	h.sweepAt(t, 0)
	h.sweepAt(t, time.Hour)
	if got := stops(h.m.Calls); !slices.Equal(got, []string{"a-3"}) || len(held) != 0 {
		t.Errorf("stops = %q, a-3-1's locks held = %q, want a-3 stopped and none held", got, held)
	}
}
