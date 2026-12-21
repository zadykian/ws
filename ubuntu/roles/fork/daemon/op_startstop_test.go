package daemon

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	incusrole "github.com/zadykian/ws/ubuntu/roles/incus"
)

// listsAfter makes incus list print list once the command line has run.
func listsAfter(m *copying, line string, list []byte) {
	if m.After == nil {
		m.After = map[string]map[string]effecttest.Result{}
	}
	m.After[line] = map[string]effecttest.Result{listCommand: {Out: list}}
}

// stopHost is a service over guest a and its fork a-1, which runs, and stops at incus stop.
func stopHost(t *testing.T) (*Service, *copying) {
	svc, m := createHost(t, roomy, guestA(), forkNode("a-1", "a", "Running", 900002, 1, ""))
	m.Results["incus stop --timeout 30 a-1"] = effecttest.Result{}
	m.Results[stopWrite("a-1", forkOf.Born)] = effecttest.Result{}
	return svc, m
}

// A command that still runs in the fork refuses its stop with exit 4, which names the count.
func TestStopRefusesWhileAScopeRuns(t *testing.T) {
	t.Parallel()
	svc, m := stopHost(t)
	m.Results[scopesLine] = effecttest.Result{Out: []byte("ws-run-0123456789abcdef.scope loaded active running ws-run\n")}
	_, err := svc.StopFork(t.Context(), wire.StopRequest{Name: "a-1"})
	if f := failIn(err); f.Code != "busy" || f.Exit != wire.ExitRunning || !strings.Contains(f.Message, "runs 1 commands") {
		t.Errorf("StopFork = %v, want busy with exit 4 and the count", err)
	}
	if called(m.Calls, "run incus stop") >= 0 {
		t.Errorf("calls = %q, want no stop", m.Calls)
	}
}

// An exec that a client holds open refuses the stop too, before its scope shows.
func TestStopRefusesWhileAnExecIsOpen(t *testing.T) {
	t.Parallel()
	svc, m := stopHost(t)
	m.Results[scopesLine] = effecttest.Result{}
	leave := svc.execs.enter("a-1")
	defer leave()
	if _, err := svc.StopFork(t.Context(), wire.StopRequest{Name: "a-1"}); failIn(err).Exit != wire.ExitRunning {
		t.Errorf("StopFork = %v, want busy with exit 4", err)
	}
}

// --force stops the fork, and counts no scope.
func TestStopForce(t *testing.T) {
	t.Parallel()
	svc, m := stopHost(t)
	listsAfter(m, "incus stop --timeout 30 a-1", instanceList(t, guestA(), forkNode("a-1", "a", "Stopped", 900002, 1, "")))
	entry, err := svc.StopFork(t.Context(), wire.StopRequest{Name: "a-1", Force: true})
	if err != nil || entry.Name != "a-1" || entry.State != "stopped" {
		t.Errorf("StopFork = %+v, %v, want a-1 stopped", entry, err)
	}
	if called(m.Calls, "stream "+scopesLine) >= 0 || called(m.Calls, "run incus stop --timeout 30 a-1") < 0 {
		t.Errorf("calls = %q, want the stop and no count", m.Calls)
	}
}

// A fork stopped already stays so, and the stop goes well.
func TestStopOfAStoppedForkChangesNothing(t *testing.T) {
	t.Parallel()
	svc, m := createHost(t, roomy, guestA(), forkNode("a-1", "a", "Stopped", 900002, 1, ""))
	if entry, err := svc.StopFork(t.Context(), wire.StopRequest{Name: "a-1"}); err != nil || entry.State != "stopped" {
		t.Errorf("StopFork = %+v, %v", entry, err)
	}
	if called(m.Calls, "run incus stop") >= 0 {
		t.Errorf("calls = %q, want no stop", m.Calls)
	}
}

// startHost is a service over guest a and its forks a-1 and a-1-1, each stopped, which incus start
// brings up.
func startHost(t *testing.T) (*Service, *copying) {
	a1, a11 := forkNode("a-1", "a", "Stopped", 900002, 1, ""), forkNode("a-1-1", "a-1", "Stopped", 900003, 2, "")
	svc, m := createHost(t, roomy, guestA(), a1, a11)
	for _, name := range []string{"a-1", "a-1-1"} {
		m.Results["incus start "+name] = effecttest.Result{}
		m.Results["incus exec "+name+" -- sh -c "+incusrole.ReadyScript] = effecttest.Result{}
	}
	listsAfter(m, "incus start a-1", instanceList(t, guestA(), forkNode("a-1", "a", "Running", 900002, 1, ""), a11))
	listsAfter(m, "incus start a-1-1", instanceList(t, guestA(), a1, forkNode("a-1-1", "a-1", "Running", 900003, 2, "")))
	return svc, m
}

// A start returns once the boot and cloud-init are over, with the fork as list shows it.
func TestStartWaitsForTheBoot(t *testing.T) {
	t.Parallel()
	svc, m := startHost(t)
	var notes []string
	entry, err := svc.StartFork(t.Context(), func(l string) { notes = append(notes, l) }, "a-1")
	if err != nil || entry.Name != "a-1" || entry.State != "running" {
		t.Fatalf("StartFork = %+v, %v, want a-1 running", entry, err)
	}
	start, ready := called(m.Calls, "run incus start a-1"), called(m.Calls, "stream incus exec a-1 -- sh -c")
	if start < 0 || ready < start || !slices.Equal(notes, []string{"fork: starting a-1"}) {
		t.Errorf("calls = %q, notes %q, want the start, then the wait for the boot", m.Calls, notes)
	}
}

// A start counts against WS_FORKS running, as an exec's does.
func TestStartKeepsWithinRunning(t *testing.T) {
	t.Parallel()
	svc, m := startHost(t)
	svc.limits.Running = 0
	if _, err := svc.StartFork(t.Context(), func(string) {}, "a-1"); failIn(err).Code != "running" {
		t.Errorf("StartFork = %v, want the running bound's refusal", err)
	}
	if called(m.Calls, "run incus start") >= 0 {
		t.Errorf("calls = %q, want no start", m.Calls)
	}
}

// The host's root reaches every fork, at any depth, and a guest the forks below it alone.
func TestRootStartsAnyFork(t *testing.T) {
	t.Parallel()
	svc, m := startHost(t)
	tree := treeOf(t, m.Results[listCommand].Out)
	op, _ := find(operations(), wire.OpStart)
	call := &Call{Ctx: t.Context(), Caller: Caller{Root: true}, Tree: tree, Svc: svc, Note: func(string) {}}
	got, err := op.run(call, json.RawMessage(`{"name":"a-1-1"}`))
	if entry, ok := got.(wire.Entry); err != nil || !ok || entry.Name != "a-1-1" {
		t.Errorf("root's start of a-1-1 = %+v, %v", got, err)
	}
	for _, caller := range []Caller{{Name: "a-1-1"}, {Name: "b"}} {
		call.Caller = caller
		if _, err := op.run(call, json.RawMessage(`{"name":"a-1-1"}`)); failIn(err).Code != wire.CodeNotFound {
			t.Errorf("%s's start of a-1-1 = %v, want not-found", caller.Name, err)
		}
	}
}

// cutting ends a context as Incus stops a fork, as a client's close or the service's restart would.
// Each later call under it fails, as a killed command would.
type cutting struct {
	*copying
	cancel context.CancelFunc
}

func (c *cutting) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out, err := c.copying.Run(ctx, name, args...)
	if name == "incus" && len(args) > 0 && args[0] == "stop" {
		c.cancel()
	}
	return out, err
}

// A stop whose client goes during incus stop still keeps its answer, so that the prune finds it
// checked.
func TestStopOutlivesItsClient(t *testing.T) {
	t.Parallel()
	svc, m := stopHost(t)
	ctx, cancel := context.WithCancel(t.Context())
	svc.M = &cutting{copying: m, cancel: cancel}
	op, _ := find(operations(), wire.OpStop)
	call := &Call{Ctx: ctx, Caller: Caller{Root: true}, Tree: treeOf(t, m.Results[listCommand].Out), Svc: svc, Note: func(string) {}}
	_, _ = op.run(call, json.RawMessage(`{"name":"a-1","force":true}`))
	if called(m.Calls, "run "+stopWrite("a-1", forkOf.Born)) < 0 {
		t.Errorf("calls = %q, want the stop's answer and its time", m.Calls)
	}
}

// listingAt runs during once its list of the given turn returns, so that a test acts between a
// tree's read and its count.
type listingAt struct {
	*copying
	turn   int
	during func()
}

func (l *listingAt) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := l.copying.Run(ctx, name, args...)
	if name+" "+strings.Join(args, " ") == listCommand {
		if l.turn--; l.turn == 0 {
			l.during()
		}
	}
	return out, err
}

// staleLists has a start end between the read of a tree and its count, in n lists from the given
// turn on, so that each of those counts is stale.
func staleLists(svc *Service, m *copying, turn, n int) {
	l := &listingAt{copying: m, turn: turn}
	l.during = func() {
		svc.giveStart("ended")
		if n--; n > 0 {
			l.turn = 1
		}
	}
	svc.reader.M = l
}

// A start whose count goes stale counts again. The third stale count fails it, so that a busy host
// never holds a start for good.
func TestTheThirdStaleCountFailsAStart(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		stale int
		want  string
	}{{2, ""}, {3, "the forks changed while a start counted them: try again"}} {
		svc, m := startHost(t)
		// The start reads the tree once before it counts.
		staleLists(svc, m, 2, c.stale)
		_, err := svc.StartFork(t.Context(), func(string) {}, "a-1")
		started := called(m.Calls, "run incus start a-1") >= 0
		if got := failIn(err); got.Message != c.want || started != (c.want == "") {
			t.Errorf("%d stale counts: StartFork = %v, started %t, want %q", c.stale, err, started, c.want)
		}
	}
}

// A start that ends between another start's read of the tree and its count runs a fork that the
// tree shows stopped, and counts no more as starting. The count reads the tree again.
func TestStartCountsAStartThatEndedSinceItsRead(t *testing.T) {
	t.Parallel()
	for turn := 1; turn <= 2; turn++ {
		a1, a2, a3 := forkNode("a-1", "a", "Running", 900002, 1, ""), forkNode("a-2", "a", "Stopped", 900003, 2, ""), forkNode("a-3", "a", "Stopped", 900004, 3, "")
		svc, m := createHost(t, Limits{Running: 2, Total: 8, Depth: 3}, guestA(), a1, a2, a3)
		m.Results["incus start a-3"] = effecttest.Result{}
		svc.inFlight.starting = map[string]bool{"a-2": true}
		svc.reader.M = &listingAt{copying: m, turn: turn, during: func() {
			svc.giveStart("a-2")
			m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), a1, forkNode("a-2", "a", "Running", 900003, 2, ""), a3)}
		}}
		if _, err := svc.StartFork(t.Context(), func(string) {}, "a-3"); failIn(err).Code != "running" || called(m.Calls, "run incus start") >= 0 {
			t.Errorf("turn %d: StartFork = %v, calls %q, want the running bound's refusal", turn, err, m.Calls)
		}
	}
}

// Incus lists a fork Running from incus start on, while its start waits for the boot. A second
// start beside it counts that fork once, so it goes through within WS_FORKS running.
func TestStartCountsABootingForkOnce(t *testing.T) {
	t.Parallel()
	a1, a2 := forkNode("a-1", "a", "Running", 900002, 1, ""), forkNode("a-2", "a", "Stopped", 900003, 2, "")
	svc, m := createHost(t, Limits{Running: 2, Total: 8, Depth: 3}, guestA(), a1, a2)
	m.Results["incus start a-2"] = effecttest.Result{}
	m.Results["incus exec a-2 -- sh -c "+incusrole.ReadyScript] = effecttest.Result{}
	listsAfter(m, "incus start a-2", instanceList(t, guestA(), a1, forkNode("a-2", "a", "Running", 900003, 2, "")))
	svc.inFlight.starting = map[string]bool{"a-1": true}
	if _, err := svc.StartFork(t.Context(), func(string) {}, "a-2"); err != nil {
		t.Fatalf("StartFork = %v, want a-2 started beside the start of a-1", err)
	}
	if called(m.Calls, "run incus start a-2") < 0 {
		t.Errorf("calls = %q, want the start of a-2", m.Calls)
	}
}
