package daemon

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// duringSearch runs act as the guard searches the fork, then answers as its search does.
func (h *idleHost) duringSearch(name string, act func()) {
	line := searchLine(name, idleBorn)
	out := h.m.Results[line].Out
	if h.m.Streamers == nil {
		h.m.Streamers = map[string]effecttest.Streamer{}
	}
	h.m.Streamers[line] = func(_ context.Context, spec effect.StreamSpec) (int, error) {
		act()
		_, err := spec.Stdout.Write(out)
		return 0, err
	}
}

// searches returns the count of the guard's searches of the fork.
func (h *idleHost) searches(name string) int {
	return len(callsWith(h.m.Calls, "stream "+searchLine(name, idleBorn)))
}

// An exec that comes during the guard's check, which may take minutes, keeps its fork running and
// whole.
func TestExecDuringTheCheckKeepsIt(t *testing.T) {
	t.Parallel()
	h := newIdleHost(t)
	h.busy["a-3"] = nil
	for _, name := range []string{"a-1", "a-2"} {
		h.duringSearch(name, func() { t.Cleanup(h.svc.execs.enter(name)) })
	}
	h.sweepAt(t, 0)
	h.sweepAt(t, time.Hour)
	if got := slices.Concat(deletes(h.m.Calls), stops(h.m.Calls)); len(got) != 0 {
		t.Errorf("deletes and stops = %q, want a-1 and a-2 kept for their execs", got)
	}
}

// A sweep asks the guard once for each idle fork, as a search may take minutes. A clean fork goes by
// that answer, and the stop of another keeps it.
func TestASweepSearchesAForkOnce(t *testing.T) {
	t.Parallel()
	h := newIdleHost(t)
	h.sweepAt(t, 0)
	h.sweepAt(t, time.Hour)
	for _, name := range []string{"a-1", "a-2", "a-3"} {
		if got := h.searches(name); got != 1 {
			t.Errorf("%d searches of %s, want one", got, name)
		}
	}
	if got := deletes(h.m.Calls); !slices.Equal(got, []string{"a-1"}) {
		t.Errorf("deletes = %q, want the clean a-1", got)
	}
	if got := callsWith(h.m.Calls, "run incus config set a-2 "); len(got) != 1 || !strings.Contains(got[0], `"commits":1`) {
		t.Errorf("writes of a-2 = %q, want its answer with the commit", got)
	}
}
