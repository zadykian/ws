package daemon

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// Two stale counts leave a create at the total its search, so it still removes its clean fork. The
// third fails it before any fork is checked, and says so.
func TestTheThirdStaleCountFailsACreate(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		stale   int
		want    string
		deleted []string
	}{{2, "", []string{"a-1"}}, {3, "the forks changed while a create counted them: try again", nil}} {
		svc, m := createHost(t, Limits{Running: 8, Total: 1, Depth: 3}, guestA(), forkNode("a-1", "a", "Stopped", 900002, 1, ""))
		removable(m, "a-1")
		svc.Clean = func(context.Context, Node) (bool, error) { return true, nil }
		// The create reads the tree once before it counts.
		staleLists(svc, m, 2, c.stale)
		_, err := svc.Create(t.Context(), "a", "", "")
		if got := failIn(err).Message; got != c.want || !slices.Equal(deletes(m.Calls), c.deleted) {
			t.Errorf("%d stale counts: Create = %v, deleted %q, want %q and %q", c.stale, err, deletes(m.Calls), c.want, c.deleted)
		}
	}
}

// The stale counts of one create add up over its picks: one before a pick and two after it fail it.
func TestAPickKeepsTheStaleCounts(t *testing.T) {
	t.Parallel()
	svc, m := createHost(t, Limits{Running: 8, Total: 1, Depth: 3}, guestA(), forkNode("a-1", "a", "Stopped", 900002, 1, ""))
	removable(m, "a-1")
	checks := 0
	svc.Clean = func(context.Context, Node) (bool, error) {
		if checks++; checks == 1 {
			staleLists(svc, m, 1, 2)
		}
		return true, nil
	}
	staleLists(svc, m, 2, 1)
	_, err := svc.Create(t.Context(), "a", "", "")
	want := "the forks changed while a create counted them: try again"
	if got := failIn(err).Message; got != want || checks != 1 || len(deletes(m.Calls)) > 0 {
		t.Errorf("Create = %v after %d checks, deleted %q, want %q after 1 and none", err, checks, deletes(m.Calls), want)
	}
}

// A create whose picks other creates take has three, even after two stale counts. The refusal
// after the third calls no fork unclean, as a clean one is left.
func TestCreateHasThreePicks(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		taken   int
		want    string
		deleted []string
	}{
		{2, "", []string{"b-3"}},
		{3, "4 forks exist, WS_FORKS total is 4, and other creates took the forks that this one picked: try again", nil},
	} {
		svc, m := createHost(t, Limits{Running: 8, Total: 4, Depth: 3}, guestA(), guestB(),
			forkNode("b-1", "b", "Stopped", 900002, 1, ""), forkNode("b-2", "b", "Stopped", 900003, 2, ""),
			forkNode("b-3", "b", "Stopped", 900004, 3, ""), forkNode("b-4", "b", "Stopped", 900005, 4, ""))
		removable(m, "b-1", "b-2", "b-3", "b-4")
		checks := 0
		svc.Clean = func(_ context.Context, n Node) (bool, error) {
			if checks++; checks <= c.taken {
				svc.inFlight.mu.Lock()
				defer svc.inFlight.mu.Unlock()
				svc.inFlight.mark(slot{id: checks, parent: "b", victim: n.Name})
			}
			return true, nil
		}
		staleLists(svc, m, 2, 2)
		_, err := svc.Create(t.Context(), "a", "", "")
		if got := failIn(err).Message; got != c.want || !slices.Equal(deletes(m.Calls), c.deleted) {
			t.Errorf("%d picks taken: Create = %v, deleted %q, want %q and %q", c.taken, err, deletes(m.Calls), c.want, c.deleted)
		}
	}
}

// A search that found no clean fork is the create's only one where nothing changed since, as each
// may run git in every running fork.
func TestCreateSearchesOnceWhereNoForkIsClean(t *testing.T) {
	t.Parallel()
	svc, m := createHost(t, Limits{Running: 8, Total: 1, Depth: 3}, guestA(), forkNode("a-1", "a", "Stopped", 900002, 1, ""))
	checks := 0
	svc.Clean = func(context.Context, Node) (bool, error) {
		checks++
		return false, nil
	}
	_, err := svc.Create(t.Context(), "a", "", "")
	if got := failIn(err).Message; !strings.Contains(got, "none is clean and idle") || checks != 1 || len(deletes(m.Calls)) > 0 {
		t.Errorf("Create = %v after %d checks, deleted %q, want none clean after 1 and a-1 kept", err, checks, deletes(m.Calls))
	}
}

// A search that found no clean fork read an older tree once a count goes stale, so the create
// searches again before it fails.
func TestCreateSearchesAgainAfterAStaleCount(t *testing.T) {
	t.Parallel()
	svc, m := createHost(t, Limits{Running: 8, Total: 1, Depth: 3}, guestA(), forkNode("a-1", "a", "Stopped", 900002, 1, ""))
	removable(m, "a-1")
	checks := 0
	svc.Clean = func(context.Context, Node) (bool, error) {
		checks++
		return checks > 1, nil
	}
	// The first list is the create's own, and the second the count before the empty search.
	staleLists(svc, m, 3, 1)
	if _, err := svc.Create(t.Context(), "a", "", ""); err != nil || !slices.Equal(deletes(m.Calls), []string{"a-1"}) {
		t.Errorf("Create = %v, deleted %q, want a-1 removed by the second search", err, deletes(m.Calls))
	}
}
