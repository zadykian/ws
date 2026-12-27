package daemon

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// scopesLine is the count of a-1's scopes.
const scopesLine = "incus exec a-1 -- systemctl list-units --type=scope --state=active --plain --no-legend --no-pager ws-run-*"

// A fork is busy while a client holds an exec open on it, or while a scope of an exec lives in it,
// as a detached process keeps its scope. A stopped fork runs none.
func TestBusyByOpenExecsAndLiveScopes(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[listCommand] = effecttest.Result{Out: family(t)}
	svc := service(t, m, &fakeListen{})
	tree := treeOf(t, family(t))
	a1, _ := tree.Node("a-1")
	a2, _ := tree.Node("a-2")

	m.Results[scopesLine] = effecttest.Result{Out: []byte("ws-run-0123456789abcdef.scope loaded active running ws-run\n")}
	if busy, err := svc.busy(t.Context(), a1); err != nil || !busy {
		t.Errorf("a live scope: busy %v, %v", busy, err)
	}
	m.Results[scopesLine] = effecttest.Result{}
	if busy, err := svc.busy(t.Context(), a1); err != nil || busy {
		t.Errorf("no scope: busy %v, %v", busy, err)
	}
	leave := svc.execs.enter("a-1")
	if busy, _ := svc.busy(t.Context(), a1); !busy {
		t.Error("an open exec: not busy")
	}
	leave()
	if svc.OpenExecs("a-1") != 0 {
		t.Errorf("open execs = %d after the leave", svc.OpenExecs("a-1"))
	}
	if busy, err := svc.busy(t.Context(), a2); err != nil || busy {
		t.Errorf("a stopped fork: busy %v, %v", busy, err)
	}
	if n := strings.Count(strings.Join(m.Calls, "\n"), "stream incus exec a-2"); n != 0 {
		t.Errorf("the stopped fork was asked %d times", n)
	}
}

// A count that fails says so, so that the reclaim keeps the fork. A list past the cap fails too, as
// a cut one may end before the scope that lives.
func TestActiveScopesFailsOnAFailedList(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("x", 64<<10) + "\nws-run-0123456789abcdef.scope loaded active running ws-run\n"
	for want, list := range map[string]effecttest.Result{
		"exit status 1":            {Err: effecttest.ExitError(1)},
		"printed past 65536 bytes": {Out: []byte(long)},
	} {
		m := effecttest.NewMachine()
		m.Results[scopesLine] = list
		svc := service(t, m, &fakeListen{})
		if n, err := svc.ActiveScopes(t.Context(), "a-1"); err == nil || !strings.Contains(err.Error(), "a-1") || !strings.Contains(err.Error(), want) {
			t.Errorf("ActiveScopes = %d, %v, want an error of a-1 with %q", n, err, want)
		}
	}
}

func TestScopeUnitsDiffer(t *testing.T) {
	t.Parallel()
	a, err := scopeUnit()
	b, _ := scopeUnit()
	if err != nil || a == b || !strings.HasPrefix(a, wire.ScopePrefix) || len(a) != len(wire.ScopePrefix)+16 {
		t.Errorf("units %q and %q, %v", a, b, err)
	}
}

// A fork whose count of scopes fails is not reclaimed, as it may run a command.
func TestTotalKeepsAForkWhoseBusyFails(t *testing.T) {
	t.Parallel()
	svc, m := createHost(t, Limits{Running: 8, Total: 1, Depth: 3}, guestA(), guestB(), forkNode("b-2", "b", "Running", 900005, 4, ""))
	svc.Clean = func(context.Context, Node) (bool, error) { return true, nil }
	svc.Busy = func(context.Context, Node) (bool, error) { return false, errors.New("no answer") }
	if _, err := svc.Create(t.Context(), "a", "", ""); err == nil || called(m.Calls, "run incus delete --force b-2") >= 0 {
		t.Errorf("Create = %v, calls %q, want b-2 kept and the create refused", err, m.Calls)
	}
}
