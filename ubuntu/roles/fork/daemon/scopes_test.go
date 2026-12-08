package daemon

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// scopesLine is the count of a-1's scopes.
const scopesLine = "incus exec a-1 -- systemctl list-units --type=scope --state=active --plain --no-legend --no-pager ws-run-*"

// A fork is busy while a client holds an exec open on it, or while a scope of an exec lives in it,
// as a detached process keeps its scope. A stopped fork runs none.
func TestBusyByOpenExecsAndLiveScopes(t *testing.T) {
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

// A count that fails says so, so that the reclaim keeps the fork.
func TestActiveScopesFailsOnAFailedList(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[scopesLine] = effecttest.Result{Err: effecttest.ExitError(1)}
	svc := service(t, m, &fakeListen{})
	if _, err := svc.ActiveScopes(t.Context(), "a-1"); err == nil {
		t.Error("a failed list counted no scope")
	}
}

func TestScopeUnitsDiffer(t *testing.T) {
	a, err := scopeUnit()
	b, _ := scopeUnit()
	if err != nil || a == b || !strings.HasPrefix(a, scopePrefix) || len(a) != len(scopePrefix)+16 {
		t.Errorf("units %q and %q, %v", a, b, err)
	}
}

// A fork whose count of scopes fails is not reclaimed, as it may run a command.
func TestTotalKeepsAForkWhoseBusyFails(t *testing.T) {
	b := guestA()
	b.Name, b.Config = "b", map[string]string{KeyID: "900009"}
	svc, m := createHost(t, Limits{Running: 8, Total: 1, Depth: 3}, guestA(), b, forkNode("b-2", "b", "Running", 900005, 4, ""))
	svc.Clean = func(context.Context, Node) (bool, error) { return true, nil }
	svc.Busy = func(context.Context, Node) (bool, error) { return false, errors.New("no answer") }
	if _, err := svc.Create(t.Context(), "a", "", ""); err == nil || called(m.Calls, "run incus delete --force b-2") >= 0 {
		t.Errorf("Create = %v, calls %q, want b-2 kept and the create refused", err, m.Calls)
	}
}
