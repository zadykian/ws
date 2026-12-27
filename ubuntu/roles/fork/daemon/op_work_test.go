package daemon

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// workNow returns what the service answers root's work.
func workNow(t *testing.T, h *host) wire.WorkReply {
	t.Helper()
	payload, err := wire.Call(wire.OpWork, nil)
	if err != nil {
		t.Fatal(err)
	}
	frames := call(t, h.svc.RootSocket, payload)
	var r wire.Reply
	var out wire.WorkReply
	if len(frames) != 1 || frames[0].Type != wire.TypeReply || wire.Decode(frames[0].Payload, &r) != nil || wire.Decode(r.Data, &out) != nil {
		t.Fatalf("work = %v", frames)
	}
	return out
}

// A command counts from its request to its end. The nc of an ssh login to the fork counts as an
// exec, which keeps the fork from the idle sweep, and as no work.
func TestWorkCountsTheOpenCommandsButTheJumps(t *testing.T) {
	t.Parallel()
	h, s := execHost(t, 8, func(ctx context.Context, _ []string, _ effect.StreamSpec) (int, error) {
		<-ctx.Done()
		return -1, ctx.Err()
	})
	if got := workNow(t, h); len(got.Commands)+len(got.Leases)+len(got.Rounds) != 0 {
		t.Errorf("an idle service runs %+v", got)
	}
	openCall(t, h.sock("a"), wire.OpExec, wire.ExecRequest{Name: "a-1", Argv: []string{"nc", "127.0.0.1", "22"}})
	<-s.execs
	if got := workNow(t, h); len(got.Commands) != 0 || h.svc.OpenExecs("a-1") != 1 {
		t.Errorf("a jump: commands %v, open execs %d; want none and 1", got.Commands, h.svc.OpenExecs("a-1"))
	}
	conn := openCall(t, h.sock("a"), wire.OpExec, wire.ExecRequest{Name: "a-1", Argv: []string{"make"}})
	<-s.execs
	if got := workNow(t, h); !maps.Equal(got.Commands, map[string]int{"a-1": 1}) {
		t.Errorf("commands %v, want a-1's one", got.Commands)
	}
	_ = conn.Close()
	waitUntil(t, func() bool { return len(workNow(t, h).Commands) == 0 })
}

// A sem run counts while it waits too, and one whose name a reload dropped counts to its end.
func TestWorkListsTheSemRuns(t *testing.T) {
	t.Parallel()
	h := semHost(t)
	first := semRun(t, h.sock("a"))
	next(t, first)
	next(t, semRun(t, h.sock("b")))
	want := []wire.Lease{{Caller: "a", Semaphore: "itest"}, {Caller: "b", Semaphore: "itest", Waits: true}}
	if got := workNow(t, h).Leases; !slices.Equal(got, want) {
		t.Errorf("leases %+v, want %+v", got, want)
	}
	h.svc.sems.SetCounts(nil)
	if got := workNow(t, h).Leases; !slices.Equal(got, want[:1]) {
		t.Errorf("leases %+v after the name was dropped, want its holder %+v", got, want[:1])
	}
	_ = first.Close()
	waitUntil(t, func() bool { return len(workNow(t, h).Leases) == 0 })
}

// A round goes on past its client, and one that waits behind it counts too.
func TestWorkListsTheRounds(t *testing.T) {
	t.Parallel()
	release, ended := make(chan struct{}), make(chan bool, 3)
	h, r := reviewHost(t, Review{Guest: "b", Parallel: 1}, waiting(release, ended))
	conn := openCall(t, h.sock("a"), wire.OpReview, wire.ReviewRequest{PR: "acme/ws#7"})
	<-r.execs
	_ = conn.Close()
	openCall(t, h.sock("a"), wire.OpReview, wire.ReviewRequest{PR: "acme/ws#7"})
	openCall(t, h.sock("a"), wire.OpReview, wire.ReviewRequest{PR: "acme/ws#8"})
	seven, eight := wire.Round{PR: "acme/ws#7", Guest: "b"}, wire.Round{PR: "acme/ws#8", Guest: "b"}
	waitUntil(t, func() bool { return slices.Equal(workNow(t, h).Rounds, []wire.Round{seven, seven, eight}) })
	if got := workNow(t, h).Commands; len(got) != 0 {
		t.Errorf("commands %v, want none beside the rounds", got)
	}
	close(release)
	waitUntil(t, func() bool { return len(workNow(t, h).Rounds) == 0 })
}

func TestWorkIsRootsAlone(t *testing.T) {
	t.Parallel()
	h := semHost(t)
	payload, err := wire.Call(wire.OpWork, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := failOf(t, call(t, h.sock("a"), payload)); got.Exit != wire.ExitNoPerm {
		t.Errorf("a guest's work fails with %+v, want exit %d", got, wire.ExitNoPerm)
	}
}
