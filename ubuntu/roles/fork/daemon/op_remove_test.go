package daemon

import (
	"context"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	incusrole "github.com/zadykian/ws/ubuntu/roles/incus"
)

// checked is the fork with the answer that its last stop kept: clean, or work in /src.
func checked(i Instance, clean bool) Instance {
	i.Config[KeyStarted], i.Config[KeyStopped] = "2026-12-04T10:00:00Z", "2026-12-04T11:00:00Z"
	i.Config[KeyGuard] = `{"at":"2026-12-04T11:00:00Z","clean":true}`
	if !clean {
		i.Config[KeyGuard] = `{"at":"2026-12-04T11:00:00Z","repos":[{"path":"/src","commits":2,"changed":["main.go"]}]}`
	}
	return i
}

// removeHost is a service over guest a and the forks, each of which it can remove.
func removeHost(t *testing.T, forks ...Instance) (*Service, *copying) {
	svc, m := createHost(t, roomy, append([]Instance{guestA()}, forks...)...)
	for _, f := range forks {
		removable(m, f.Name)
	}
	return svc, m
}

// deletes returns the forks that Incus deleted, in their order.
func deletes(calls []string) []string { return callsWith(calls, "run incus delete --force ") }

// A fork whose stop found work stays, and the refusal names its repository and what it holds.
func TestRemoveRefusesAGuardedFork(t *testing.T) {
	t.Parallel()
	svc, m := removeHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), false))
	_, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1"})
	f := failIn(err)
	if f.Code != "guarded" || f.Exit != wire.ExitGuarded || !strings.Contains(f.Message, "/src (2 commits no remote holds; changed main.go)") {
		t.Errorf("RemoveForks = %v, want the guard's refusal naming /src", err)
	}
	if d := deletes(m.Calls); len(d) > 0 {
		t.Errorf("deleted %q, want none", d)
	}
}

// --force removes a fork with work, and checks nothing.
func TestRemoveForceTakesIt(t *testing.T) {
	t.Parallel()
	svc, m := removeHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), false))
	reply, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1", Force: true})
	if err != nil || strings.Join(reply.Forks, " ") != "a-1" || strings.Join(deletes(m.Calls), " ") != "a-1" {
		t.Errorf("RemoveForks = %+v, %v, deleted %q, want a-1", reply, err, deletes(m.Calls))
	}
}

// A fork with forks of its own stays without --tree, whatever --force.
func TestRemoveRefusesAForkWithForks(t *testing.T) {
	t.Parallel()
	svc, m := removeHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true),
		checked(forkNode("a-1-1", "a-1", "Stopped", 900003, 2, ""), true))
	_, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1", Force: true})
	if f := failIn(err); f.Code != "has-forks" || !strings.Contains(f.Message, "a-1-1") || len(deletes(m.Calls)) > 0 {
		t.Errorf("RemoveForks = %v, deleted %q, want has-forks and none deleted", err, deletes(m.Calls))
	}
}

// --tree removes the fork's subtree, the deepest first, so that no fork outlives its parent.
func TestRemoveTreeGoesDeepestFirst(t *testing.T) {
	t.Parallel()
	svc, m := removeHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true),
		checked(forkNode("a-1-1", "a-1", "Stopped", 900003, 2, ""), true),
		checked(forkNode("a-1-1-1", "a-1-1", "Stopped", 900004, 3, ""), true),
		checked(forkNode("a-2", "a", "Stopped", 900005, 4, ""), true))
	reply, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1", Tree: true})
	if err != nil || strings.Join(deletes(m.Calls), " ") != "a-1-1-1 a-1-1 a-1" || len(reply.Forks) != 3 {
		t.Errorf("RemoveForks = %+v, %v, deleted %q, want the deepest first and a-2 kept", reply, err, deletes(m.Calls))
	}
}

// One fork with work in the subtree refuses the whole call: none goes.
func TestRemoveTreeRefusesWholeWhereOneIsGuarded(t *testing.T) {
	t.Parallel()
	svc, m := removeHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true),
		checked(forkNode("a-1-1", "a-1", "Stopped", 900003, 2, ""), false))
	_, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1", Tree: true})
	if f := failIn(err); f.Code != "guarded" || !strings.Contains(f.Message, "a-1-1 holds work") || len(deletes(m.Calls)) > 0 {
		t.Errorf("RemoveForks = %v, deleted %q, want the guard's refusal and none deleted", err, deletes(m.Calls))
	}
}

// A --tree removal that fails partway names the forks it removed, as a failure carries no reply.
func TestRemoveTreeThatFailsNamesTheForksGone(t *testing.T) {
	t.Parallel()
	svc, m := removeHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true),
		checked(forkNode("a-1-1", "a-1", "Stopped", 900003, 2, ""), true))
	m.Results["incus delete --force a-1"] = effecttest.Result{Err: effecttest.ExitError(1)}
	_, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1", Tree: true})
	if f := failIn(err); !strings.Contains(f.Message, "a-1-1") || f.Exit != wire.ExitSoftware {
		t.Errorf("RemoveForks = %v, want a fail that names a-1-1", err)
	}
}

// On a full pool incus stop stops a fork, then fails. Nothing is forced, its removal goes on and
// deletes it, and the journal names the stop's failure.
func TestRemoveDropsAForkWhoseStopFailed(t *testing.T) {
	t.Parallel()
	svc, m := removeHost(t, forkNode("a-1", "a", "Running", 900002, 1, ""))
	m.Results["incus stop --timeout 30 a-1"] = effecttest.Result{Err: effecttest.ExitError(1)}
	listsAfter(m, "incus stop --timeout 30 a-1", instanceList(t, guestA(), forkNode("a-1", "a", "Stopped", 900002, 1, "")))
	var journal []string
	svc.Log = func(l string) { journal = append(journal, l) }
	reply, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1", Force: true})
	if err != nil || strings.Join(reply.Forks, " ") != "a-1" || strings.Join(deletes(m.Calls), " ") != "a-1" {
		t.Errorf("RemoveForks = %+v, %v, deleted %q, want a-1 removed", reply, err, deletes(m.Calls))
	}
	if logged := strings.Join(journal, "\n"); !strings.Contains(logged, "a-1 is removed, though its stop failed") {
		t.Errorf("journal %q, want the stop's failure", journal)
	}
	if called(m.Calls, "run incus stop --force") >= 0 {
		t.Errorf("calls = %q, want no forced stop", m.Calls)
	}
}

// A removal whose stop and drop both fail names both.
func TestRemoveThatFailsNamesTheStopAndTheDrop(t *testing.T) {
	t.Parallel()
	svc, m := removeHost(t, forkNode("a-1", "a", "Running", 900002, 1, ""))
	m.Results["incus stop --timeout 30 a-1"] = effecttest.Result{Err: effecttest.ExitError(1)}
	m.Results["incus delete --force a-1"] = effecttest.Result{Err: effecttest.ExitError(1)}
	_, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1", Force: true})
	if err == nil || !strings.Contains(err.Error(), "incus stop --timeout 30 a-1") || !strings.Contains(err.Error(), "incus delete --force a-1") {
		t.Errorf("RemoveForks = %v, want the stop's and the drop's failures", err)
	}
}

// A removal runs each part's Removing and Removed hooks, the last part's first.
func TestRemoveRunsThePartsHooksInReverse(t *testing.T) {
	t.Parallel()
	svc, _ := removeHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true))
	var order []string
	part := func(name string) Part {
		return Part{Name: name,
			Removing: func(context.Context, Fork) error { order = append(order, name+" removing"); return nil },
			Removed:  func(context.Context, Fork) error { order = append(order, name+" removed"); return nil }}
	}
	svc.Parts = []Part{part("one"), part("two")}
	if _, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(order, ", "); got != "two removing, one removing, two removed, one removed" {
		t.Errorf("hooks ran %s", got)
	}
}

// A removal marks no fork while the guard checks, so that a create still counts it and finds its
// label where the guard keeps it.
func TestRemoveMarksNoneWhileItChecks(t *testing.T) {
	t.Parallel()
	svc, m := removeHost(t, forkNode("a-1", "a", "Stopped", 900002, 1, ""))
	for _, c := range []string{"incus start a-1", "incus exec a-1 -- sh -c " + incusrole.ReadyScript, "incus stop --timeout 30 a-1",
		"incus config set a-1 " + KeyStopped + "=2026-12-01T10:00:00Z"} {
		m.Results[c] = effecttest.Result{}
	}
	marked := true
	svc.Parts = []Part{{Name: "probe", Starting: func(context.Context, Fork) error {
		removing, _ := svc.inFlight.held()
		marked = removing["a-1"]
		return nil
	}}}
	if _, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1"}); failIn(err).Code != "guarded" || marked {
		t.Errorf("RemoveForks = %v, marked during the check %v, want a refusal and no mark", err, marked)
	}
}

// A check whose start failed past incus start stops the fork, which would run outside WS_FORKS
// running else.
func TestRemoveStopsAForkWhoseCheckStartFailed(t *testing.T) {
	t.Parallel()
	svc, m := removeHost(t, forkNode("a-1", "a", "Stopped", 900002, 1, ""))
	m.Results["incus start a-1"] = effecttest.Result{}
	m.Results["incus exec a-1 -- sh -c "+incusrole.ReadyScript] = effecttest.Result{Err: effecttest.ExitError(1)}
	m.Results["incus stop --timeout 30 a-1"] = effecttest.Result{}
	m.Results["incus config set a-1 "+KeyStopped+"=2026-12-01T10:00:00Z"] = effecttest.Result{}
	_, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1"})
	if called(m.Calls, "run incus stop --timeout 30 a-1") < 0 || failIn(err).Code != "guarded" {
		t.Errorf("RemoveForks = %v, calls %q, want a-1 stopped and a refusal", err, m.Calls)
	}
}

// vanishing is the machine whose list shows after's forks once read reads times.
type vanishing struct {
	*copying
	reads int
	after []byte
}

func (v *vanishing) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if name+" "+strings.Join(args, " ") == listCommand {
		if v.reads--; v.reads < 0 {
			return v.after, nil
		}
	}
	return v.copying.Run(ctx, name, args...)
}

// A fork that another removal took before the locks were held is not found, and none is checked.
func TestRemoveOfAForkGoneUnderItsLocks(t *testing.T) {
	t.Parallel()
	svc, m := removeHost(t, forkNode("a-1", "a", "Stopped", 900002, 1, ""))
	svc.reader.M = &vanishing{copying: m, reads: 1, after: instanceList(t, guestA())}
	if _, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1"}); failIn(err).Code != wire.CodeNotFound {
		t.Errorf("RemoveForks = %v, want not-found", err)
	}
	if called(m.Calls, "run incus start") >= 0 {
		t.Errorf("calls = %q, want no check of a fork that is gone", m.Calls)
	}
}

// A fork that a removal holds refuses a second removal, an exec's start and a stop.
func TestRemoveHoldsItsForks(t *testing.T) {
	t.Parallel()
	svc, _ := removeHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true))
	svc.inFlight.removing = map[string]bool{"a-1": true}
	if _, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1"}); failIn(err).Code != "busy" {
		t.Errorf("RemoveForks = %v, want busy", err)
	}
	if err := svc.ready(&Call{Ctx: t.Context()}, "a-1", ""); failIn(err).Code != "busy" {
		t.Errorf("ready = %v, want busy", err)
	}
	if _, err := svc.StopFork(t.Context(), wire.StopRequest{Name: "a-1"}); failIn(err).Code != "busy" {
		t.Errorf("StopFork = %v, want busy", err)
	}
}

// A fork stopped outside the service holds no answer of its stop, so the removal starts it, and
// its stop checks it.
func TestRemoveChecksAForkStoppedOutside(t *testing.T) {
	t.Parallel()
	outside := forkNode("a-1", "a", "Stopped", 900002, 1, "")
	svc, m := removeHost(t, outside)
	for _, c := range []string{"incus start a-1", "incus exec a-1 -- sh -c " + incusrole.ReadyScript, "incus stop --timeout 30 a-1",
		"incus config set a-1 " + KeyStopped + "=2026-12-01T10:00:00Z"} {
		m.Results[c] = effecttest.Result{}
	}
	_, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1"})
	if start := called(m.Calls, "run incus start a-1"); start < 0 || called(m.Calls[start:], "run incus stop --timeout 30 a-1") < 0 {
		t.Errorf("calls = %q, want a-1 started and stopped", m.Calls)
	}
	if f := failIn(err); f.Code != "guarded" || len(deletes(m.Calls)) > 0 {
		t.Errorf("RemoveForks = %v, want a refusal, as the list shows no answer still", err)
	}
}

// ending is the machine whose commands fail once their context ends, as a real one's do.
type ending struct{ *copying }

func (e ending) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return e.copying.Run(ctx, name, args...)
}

// A client that leaves while the check boots the fork still gets it stopped, so that no fork runs
// outside WS_FORKS running.
func TestRemoveStopsTheCheckedForkPastTheClient(t *testing.T) {
	t.Parallel()
	svc, m := removeHost(t, forkNode("a-1", "a", "Stopped", 900002, 1, ""))
	for _, c := range []string{"incus start a-1", "incus exec a-1 -- sh -c " + incusrole.ReadyScript, "incus stop --timeout 30 a-1",
		"incus config set a-1 " + KeyStopped + "=2026-12-01T10:00:00Z"} {
		m.Results[c] = effecttest.Result{}
	}
	ctx, leave := context.WithCancel(t.Context())
	defer leave()
	svc.M = ending{m}
	svc.Parts = []Part{{Name: "client", Started: func(context.Context, Fork) error { leave(); return nil }}}
	_, _ = svc.RemoveForks(ctx, wire.RemoveRequest{Name: "a-1"})
	if start := called(m.Calls, "run incus start a-1"); start < 0 || called(m.Calls[start:], "run incus stop --timeout 30 a-1") < 0 {
		t.Errorf("calls = %q, want a-1 started and stopped", m.Calls)
	}
}

// A check removes none, and names the subtree and the forks in it that hold work.
func TestRemoveCheckNamesTheWorkAndRemovesNone(t *testing.T) {
	t.Parallel()
	svc, m := removeHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true),
		checked(forkNode("a-1-1", "a-1", "Stopped", 900003, 2, ""), false))
	reply, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-1", Tree: true, Check: true})
	if err != nil || strings.Join(reply.Forks, " ") != "a-1 a-1-1" || len(reply.Guarded) != 1 || reply.Guarded[0].Name != "a-1-1" {
		t.Errorf("RemoveForks = %+v, %v, want a-1 and a-1-1, a-1-1 with work", reply, err)
	}
	if d := deletes(m.Calls); len(d) > 0 {
		t.Errorf("deleted %q, want none", d)
	}
}
