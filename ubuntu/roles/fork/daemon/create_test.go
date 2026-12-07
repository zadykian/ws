package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// forkNode is a fork of parent as Incus lists it, born on the day of its number.
func forkNode(name, parent, status string, id, day int, label string) Instance {
	return Instance{Name: name, Status: status, Profiles: []string{handles.ForkProfile}, Config: map[string]string{
		KeyID: strconv.Itoa(id), KeyParent: parent, KeyLabel: label, KeyBorn: "2026-12-0" + strconv.Itoa(day) + "T10:00:00Z"}}
}

// createHost is a service whose forks take no part, so that a test sees the create alone, over the
// instances listed and the limits.
func createHost(t *testing.T, l Limits, all ...Instance) (*Service, *copying) {
	svc, m, _ := lifecycleHost(t)
	svc.Parts = nil
	svc.limits = l
	svc.Now = func() time.Time { return forkOf.Born }
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, all...)}
	for _, i := range all {
		for n := 1; n < 9; n++ {
			m.Results["incus config set "+i.Name+" user.ws.seq="+strconv.Itoa(n)] = effecttest.Result{}
			m.Results["incus config set "+i.Name+"-"+strconv.Itoa(n)+" user.ws.born=2026-12-05T10:00:00Z"] = effecttest.Result{}
		}
	}
	return svc, m
}

// roomy is limits that refuse no create.
var roomy = Limits{Running: 8, Total: 8, Depth: 3}

// The name is PARENT-N, N written to the parent before the copy, so a failed copy never gives its
// N again. N passes a name that an instance holds.
func TestNameNeverReusesN(t *testing.T) {
	a := guestA()
	a.Config[KeySeq] = "3"
	svc, m := createHost(t, roomy, a, forkNode("a-4", "a", "Stopped", 900002, 1, ""))
	m.copyErr = errors.New("no room")
	if _, err := svc.Create(t.Context(), "a", "", ""); err == nil {
		t.Fatal("a failed copy made a fork")
	}
	set := called(m.Calls, "run incus config set a user.ws.seq=5")
	if set < 0 || set > called(m.Calls, "run incus copy") || m.copies[0][2] != "a-5" {
		t.Errorf("calls = %q, copies %q, want seq 5 written before the copy of a-5", m.Calls, m.copies)
	}
}

// A label that one of the caller's forks holds returns that fork and makes none.
func TestLabelReturnsTheHeldFork(t *testing.T) {
	svc, m := createHost(t, roomy, guestA(), forkNode("a-1", "a", "Stopped", 900002, 1, "fix"))
	r, err := svc.Create(t.Context(), "a", "fix", "/src")
	if err != nil || r.New || r.Fork.Name != "a-1" || len(m.copies) != 0 {
		t.Errorf("Create = %+v, %v, copies %q, want a-1 and no copy", r, err, m.copies)
	}
}

// A label is its parent's own: a sibling's fork or a grandchild that holds the label is not the
// caller's.
func TestLabelIsTheParentsOwn(t *testing.T) {
	svc, m := createHost(t, roomy, guestA(), forkNode("a-1", "a", "Running", 900002, 1, ""),
		forkNode("a-1-1", "a-1", "Stopped", 900003, 2, ""), forkNode("a-1-1-1", "a-1-1", "Stopped", 900004, 3, "fix"),
		forkNode("a-2", "a", "Stopped", 900005, 4, "fix"))
	r, err := svc.Create(t.Context(), "a-1", "fix", "")
	if err != nil || !r.New || r.Fork.Name != "a-1-2" || len(m.copies) != 1 {
		t.Errorf("Create = %+v, %v, copies %q, want a new a-1-2", r, err, m.copies)
	}
}

// A fork past WS_FORKS depth is refused before any copy.
func TestCreateRefusesPastDepth(t *testing.T) {
	svc, m := createHost(t, Limits{Running: 8, Total: 8, Depth: 1}, guestA(), forkNode("a-1", "a", "Running", 900002, 1, ""))
	_, err := svc.Create(t.Context(), "a-1", "", "")
	if f := failIn(err); f.Code != "depth" || f.Exit != wire.ExitNoPerm || len(m.copies) != 0 {
		t.Errorf("Create = %v, copies %q, want the depth refused", err, m.copies)
	}
}

// The forks that run and the creates in flight count against WS_FORKS running.
func TestCreateRefusesPastRunningCountingPending(t *testing.T) {
	svc, m := createHost(t, Limits{Running: 2, Total: 8, Depth: 3}, guestA(), forkNode("a-1", "a", "Running", 900002, 1, ""))
	svc.creating.pending = 1
	_, err := svc.Create(t.Context(), "a", "", "")
	if f := failIn(err); f.Code != "running" || f.Exit != wire.ExitTempFail || len(m.copies) != 0 {
		t.Errorf("Create = %v, copies %q, want running refused", err, m.copies)
	}
}

// At WS_FORKS total a create removes the oldest fork that is clean, runs no command, holds no fork
// and is not above the caller.
func TestTotalRemovesTheOldestCleanIdleFork(t *testing.T) {
	b := guestA()
	b.Name, b.Config = "b", map[string]string{KeyID: "900009"}
	svc, m := createHost(t, Limits{Running: 8, Total: 4, Depth: 3}, guestA(), b,
		forkNode("a-1", "a", "Running", 900002, 1, ""), forkNode("a-1-1", "a-1", "Stopped", 900003, 2, ""),
		forkNode("b-1", "b", "Running", 900004, 3, ""), forkNode("b-2", "b", "Stopped", 900005, 4, ""))
	svc.Clean = func(context.Context, Node) (bool, error) { return true, nil }
	svc.Busy = func(_ context.Context, n Node) (bool, error) { return n.Name == "b-1", nil }
	m.Results["incus delete --force b-2"] = effecttest.Result{}
	m.Results["rm -rf -- /run/ws/guests/b-2"] = effecttest.Result{}
	if _, err := svc.Create(t.Context(), "a-1-1", "", ""); err != nil {
		t.Fatal(err)
	}
	removed := called(m.Calls, "run incus delete --force")
	if removed < 0 || m.Calls[removed] != "run incus delete --force b-2" || removed > called(m.Calls, "run incus copy") {
		t.Errorf("calls = %q, want b-2 removed before the copy", m.Calls)
	}
}

// At WS_FORKS total a create removes no fork whose own create is in flight, which has no birth yet.
func TestTotalSkipsAForkWhoseCreateIsInFlight(t *testing.T) {
	b := guestA()
	b.Name, b.Config = "b", map[string]string{KeyID: "900009"}
	unborn := forkNode("b-3", "b", "Stopped", 900006, 1, "")
	delete(unborn.Config, KeyBorn)
	svc, m := createHost(t, Limits{Running: 8, Total: 2, Depth: 3}, guestA(), b, forkNode("b-2", "b", "Stopped", 900005, 4, ""), unborn)
	svc.Clean = func(context.Context, Node) (bool, error) { return true, nil }
	m.Results["incus delete --force b-2"] = effecttest.Result{}
	m.Results["rm -rf -- /run/ws/guests/b-2"] = effecttest.Result{}
	if _, err := svc.Create(t.Context(), "a", "", ""); err != nil {
		t.Fatal(err)
	}
	if called(m.Calls, "run incus delete --force b-3") >= 0 || called(m.Calls, "run incus delete --force b-2") < 0 {
		t.Errorf("calls = %q, want b-2 removed and b-3 kept", m.Calls)
	}
}

// copyingWhile runs during once, as the first copy has made its fork, so that a test acts while
// that create is in flight.
type copyingWhile struct {
	*copying
	during func()
}

func (c *copyingWhile) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := c.copying.Run(ctx, name, args...)
	if during := c.during; during != nil && name == "incus" && len(args) > 0 && args[0] == "copy" {
		c.during = nil
		during()
	}
	return out, err
}

// A create in flight counts once against WS_FORKS total, though Incus lists its fork before the
// create ends. Another parent's create below the total then removes nothing and is not refused.
func TestTotalCountsACreateInFlightOnce(t *testing.T) {
	b := guestA()
	b.Name, b.Config = "b", map[string]string{KeyID: "900009"}
	forks := []Instance{guestA(), b, forkNode("b-1", "b", "Stopped", 900002, 1, ""), forkNode("b-2", "b", "Stopped", 900003, 2, "")}
	svc, m := createHost(t, Limits{Running: 8, Total: 4, Depth: 3}, forks...)
	unborn := forkNode("a-1", "a", "Stopped", 900004, 3, "")
	delete(unborn.Config, KeyBorn)
	m.after = instanceList(t, append(forks, unborn)...)
	var second wire.CreateReply
	var secondErr error
	svc.M = &copyingWhile{copying: m, during: func() { second, secondErr = svc.Create(t.Context(), "b", "", "") }}
	if _, err := svc.Create(t.Context(), "a", "", ""); err != nil {
		t.Fatal(err)
	}
	if secondErr != nil || second.Fork.Name != "b-3" || called(m.Calls, "run incus delete") >= 0 {
		t.Errorf("b's create = %+v, %v, calls %q, want b-3 made and no fork removed", second, secondErr, m.Calls)
	}
}

// At WS_FORKS total a create removes no fork that holds a fork, even the oldest that is not above
// the caller: its forks would lose their parent.
func TestTotalSkipsAForkThatHoldsAFork(t *testing.T) {
	b := guestA()
	b.Name, b.Config = "b", map[string]string{KeyID: "900009"}
	svc, m := createHost(t, Limits{Running: 8, Total: 3, Depth: 3}, guestA(), b,
		forkNode("b-1", "b", "Stopped", 900004, 1, ""), forkNode("b-1-1", "b-1", "Stopped", 900005, 2, ""),
		forkNode("b-2", "b", "Stopped", 900006, 3, ""))
	svc.Clean = func(context.Context, Node) (bool, error) { return true, nil }
	m.Results["incus delete --force b-1-1"] = effecttest.Result{}
	m.Results["rm -rf -- /run/ws/guests/b-1-1"] = effecttest.Result{}
	if _, err := svc.Create(t.Context(), "a", "", ""); err != nil {
		t.Fatal(err)
	}
	if removed := called(m.Calls, "run incus delete --force"); removed < 0 || m.Calls[removed] != "run incus delete --force b-1-1" {
		t.Errorf("calls = %q, want b-1-1 removed and b-1 kept", m.Calls)
	}
}

// At WS_FORKS total a create removes no fork that another create already removes: each removal
// makes room for one create alone.
func TestTotalSkipsAForkAnotherCreateRemoves(t *testing.T) {
	b := guestA()
	b.Name, b.Config = "b", map[string]string{KeyID: "900009"}
	svc, m := createHost(t, Limits{Running: 8, Total: 2, Depth: 3}, guestA(), b,
		forkNode("b-1", "b", "Stopped", 900004, 1, ""), forkNode("b-2", "b", "Stopped", 900005, 2, ""),
		forkNode("b-3", "b", "Stopped", 900006, 3, ""))
	svc.Clean = func(context.Context, Node) (bool, error) { return true, nil }
	svc.creating.removing, svc.creating.pending = map[string]bool{"b-1": true}, 1
	m.Results["incus delete --force b-2"] = effecttest.Result{}
	m.Results["rm -rf -- /run/ws/guests/b-2"] = effecttest.Result{}
	if _, err := svc.Create(t.Context(), "a", "", ""); err != nil {
		t.Fatal(err)
	}
	if removed := called(m.Calls, "run incus delete --force"); removed < 0 || m.Calls[removed] != "run incus delete --force b-2" {
		t.Errorf("calls = %q, want b-2 removed and b-1 left to the other create", m.Calls)
	}
}

// At WS_FORKS total with no fork to remove, a create is refused, and names the stopped forks below
// the caller alone.
func TestTotalRefusesWithNoneToRemoveAndListsTheSubtreesStopped(t *testing.T) {
	b := guestA()
	b.Name, b.Config = "b", map[string]string{KeyID: "900009"}
	svc, m := createHost(t, Limits{Running: 8, Total: 3, Depth: 3}, guestA(), b,
		forkNode("a-1", "a", "Stopped", 900002, 1, ""), forkNode("a-2", "a", "Running", 900003, 2, ""),
		forkNode("b-1", "b", "Stopped", 900004, 3, ""))
	_, err := svc.Create(t.Context(), "a", "", "")
	f := failIn(err)
	if f.Code != "total" || f.Exit != wire.ExitTempFail || !strings.HasSuffix(f.Message, ": a-1") || len(m.copies) != 0 {
		t.Errorf("Create = %v, want total refused naming a-1 alone", err)
	}
}

// create acts on the caller alone: the host's root, which is no guest, makes no fork.
func TestCreateIsOnSelf(t *testing.T) {
	op, _ := find(operations(), wire.OpCreate)
	if op.Scope != OnSelf {
		t.Errorf("create's scope is %d, want OnSelf", op.Scope)
	}
	call := &Call{Ctx: t.Context(), Caller: Caller{Root: true}, Tree: treeOf(t, family(t))}
	if _, err := op.run(call, json.RawMessage(`{}`)); failIn(err).Code != "no-caller" {
		t.Errorf("root's create = %v, want no-caller", err)
	}
	for _, args := range []string{`{"label":"Fix"}`, `{"label":"a-2"}`, `{"dir":"src"}`, `{"dir":"/a\u0000b"}`} {
		if _, err := op.run(&Call{Ctx: t.Context(), Caller: Caller{Name: "a"}, Tree: call.Tree}, json.RawMessage(args)); failIn(err).Code != "bad-request" {
			t.Errorf("%s = %v, want bad-request", args, err)
		}
	}
}

// A create that goes well names the fork as list does, made for the directory.
func TestCreateRepliesWithTheNewFork(t *testing.T) {
	svc, m := createHost(t, roomy, guestA())
	r, err := svc.Create(t.Context(), "a", "fix", "/src")
	want := wire.CreateReply{Fork: wire.Entry{Name: "a-1", Parent: "a", Label: "fix", State: "stopped", Dir: "/src", Depth: 1}, New: true}
	if err != nil || r != want {
		t.Errorf("Create = %+v, %v, want %+v", r, err, want)
	}
	if args := strings.Join(m.copies[0], " "); !strings.HasPrefix(args, "copy a a-1 ") {
		t.Errorf("incus %s", args)
	}
}

// failOf returns the fail that err carries, or a zero one.
func failIn(err error) wire.Fail {
	var f wire.Fail
	errors.As(err, &f)
	return f
}
