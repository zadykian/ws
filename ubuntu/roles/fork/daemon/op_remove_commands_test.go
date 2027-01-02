package daemon

import (
	"maps"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// runningHost is a service over guest a, its running fork a-1 and a-1's running fork a-1-1, both
// clean. scopes are the counts of their scopes, by fork, which show none where it holds none.
func runningHost(t *testing.T, scopes map[string]effecttest.Result) (*Service, *copying) {
	svc, m := removeHost(t, forkNode("a-1", "a", "Running", 900002, 1, ""), forkNode("a-1-1", "a-1", "Running", 900003, 2, ""))
	for _, name := range []string{"a-1", "a-1-1"} {
		m.Results[scopesOf(name)] = scopes[name]
		m.Results["incus stop --timeout 30 "+name] = effecttest.Result{}
	}
	return svc, m
}

// scopesOf is the count of the fork's scopes.
func scopesOf(name string) string { return strings.Replace(scopesLine, "a-1", name, 1) }

// liveScope is the count's answer of a fork with one live scope.
var liveScope = effecttest.Result{Out: []byte("ws-run-0123456789abcdef.scope loaded active running ws-run\n")}

// A command that runs in any fork of the subtree refuses the whole removal with exit 4, which names
// that fork and its count, before the guard's search.
func TestRemoveRefusesAForkThatRunsACommand(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		scopes map[string]effecttest.Result
		open   int
		want   string
	}{
		{"a detached process's scope", map[string]effecttest.Result{"a-1": liveScope}, 0, "a-1 runs 1 commands of"},
		{"two execs that clients hold open, one yet without its scope", map[string]effecttest.Result{"a-1": liveScope}, 2, "a-1 runs 2 commands of"},
		{"a command in a fork of the fork", map[string]effecttest.Result{"a-1-1": liveScope}, 0, "a-1-1 runs 1 commands of"},
		{"beside a count that fails", map[string]effecttest.Result{"a-1": {Err: effecttest.ExitError(1)}, "a-1-1": liveScope}, 0, "a-1-1 runs 1 commands of"},
	} {
		svc, m := runningHost(t, c.scopes)
		for range c.open {
			defer svc.execs.enter("a-1")()
		}
		_, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1", Tree: true})
		if f := failIn(err); f.Code != "busy" || f.Exit != wire.ExitRunning || !strings.HasPrefix(f.Message, c.want) ||
			!strings.Contains(f.Message, "ws ubuntu guest fork stop --force") || !strings.Contains(f.Message, "ws ubuntu host forks stop --force") {
			t.Errorf("%s: RemoveForks = %v, want busy with exit 4, %q and each side's stop", c.name, err, c.want)
		}
		if searches := callsWith(m.Calls, "stream incus exec a-1 -- bash"); len(searches) > 0 || len(deletes(m.Calls)) > 0 {
			t.Errorf("%s: calls = %q, want no search and no removal", c.name, m.Calls)
		}
	}
}

// A running fork with no command and no work goes unasked, and --force takes one that runs a
// command, which it does not count.
func TestRemoveTakesARunningFork(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		scopes  map[string]effecttest.Result
		force   bool
		counted int
	}{
		{nil, false, 1},
		{map[string]effecttest.Result{"a-1": liveScope}, true, 0},
	} {
		svc, m := runningHost(t, c.scopes)
		reply, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1", Tree: true, Force: c.force})
		if err != nil || strings.Join(reply.Forks, " ") != "a-1-1 a-1" || len(deletes(m.Calls)) != 2 {
			t.Errorf("force %v: RemoveForks = %+v, %v, deleted %q, want both forks gone", c.force, reply, err, deletes(m.Calls))
		}
		if n := len(callsWith(m.Calls, "stream "+scopesLine)); n != c.counted {
			t.Errorf("force %v: counted a-1's commands %d times, want %d", c.force, n, c.counted)
		}
	}
}

// A count that fails reads as a fork that the guard could not check. The removal refuses it with
// exit 3 and names the cause.
func TestRemoveRefusesAForkWhoseCommandsDoNotCount(t *testing.T) {
	t.Parallel()
	svc, m := runningHost(t, map[string]effecttest.Result{"a-1": {Err: effecttest.ExitError(1)}})
	_, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1", Tree: true})
	if f := failIn(err); f.Code != "guarded" || f.Exit != wire.ExitGuarded ||
		!strings.Contains(f.Message, "a-1 is unchecked: the count of its commands: systemctl list-units: ") || len(deletes(m.Calls)) > 0 {
		t.Errorf("RemoveForks = %v, deleted %q, want exit 3 with the cause and none deleted", err, deletes(m.Calls))
	}
}

// A check refuses nothing. It gives the count of each fork that runs a command, and names one whose
// count failed as unchecked.
func TestRemoveCheckGivesTheCommands(t *testing.T) {
	t.Parallel()
	svc, m := runningHost(t, map[string]effecttest.Result{"a-1": {Err: effecttest.ExitError(1)}, "a-1-1": liveScope})
	reply, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1", Tree: true, Check: true})
	if err != nil || !maps.Equal(reply.Commands, map[string]int{"a-1-1": 1}) || len(deletes(m.Calls)) > 0 {
		t.Errorf("RemoveForks = %+v, %v, deleted %q, want a-1-1's one command and none deleted", reply, err, deletes(m.Calls))
	}
	if len(reply.Guarded) != 1 || reply.Guarded[0].Name != "a-1" || !reply.Guarded[0].Unchecked {
		t.Errorf("guarded = %+v, want a-1 alone, unchecked", reply.Guarded)
	}
}
