package daemon

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	incusrole "github.com/zadykian/ws/ubuntu/roles/incus"
)

// The lines of the binary's sums, its push and its move, for the fork a-1.
const (
	hostSumLine = "sha256sum -- /usr/local/bin/ws"
	forkSumLine = "incus exec a-1 -- sh -c " + incusrole.SumScript + " sh /usr/local/bin/ws"
	pushLine    = "incus file push --create-dirs --uid 0 --gid 0 --mode 0755 /usr/local/bin/ws a-1/usr/local/bin/ws.ws-new"
	moveLine    = "incus exec a-1 -- mv -f -- /usr/local/bin/ws.ws-new /usr/local/bin/ws"
)

// binaryHost is a service over guest a and its forks a-1, which runs, and a-2, which is stopped,
// with the binary part alone. The host's ws has the sum aaa, and a-1's the sum given.
func binaryHost(t *testing.T, forkSum effecttest.Result) (*Service, *copying, *[]string) {
	svc, m := createHost(t, roomy, guestA(), forkNode("a-1", "a", "Running", 900002, 1, ""), forkNode("a-2", "a", "Stopped", 900003, 1, ""))
	svc.Parts = []Part{binaryPart(svc)}
	var mu sync.Mutex
	var logs []string
	svc.Log = func(l string) {
		mu.Lock()
		defer mu.Unlock()
		logs = append(logs, l)
	}
	m.Results[hostSumLine] = effecttest.Result{Out: []byte("aaa  /usr/local/bin/ws\n")}
	m.Results[forkSumLine] = forkSum
	m.Results[pushLine] = effecttest.Result{}
	m.Results[moveLine] = effecttest.Result{}
	return svc, m, &logs
}

// started runs the binary part's Started hook on a-1.
func started(t *testing.T, svc *Service) {
	if err := svc.Parts[0].Started(t.Context(), Fork{Name: "a-1"}); err != nil {
		t.Fatal(err)
	}
}

// A fork whose ws differs from the host's, or lacks one, gets the host's.
func TestBinaryPushedWhereTheSumDiffers(t *testing.T) {
	t.Parallel()
	for _, sum := range []effecttest.Result{{Out: []byte("bbb  /usr/local/bin/ws\n")}, {Err: effecttest.ExitError(3)}} {
		svc, m, _ := binaryHost(t, sum)
		started(t, svc)
		if called(m.Calls, "run "+pushLine) < 0 {
			t.Errorf("fork's sum %q: calls = %q, want the push", sum.Out, m.Calls)
		}
	}
}

// A fork whose ws is the host's gets no push.
func TestBinaryLeftWhereItMatches(t *testing.T) {
	t.Parallel()
	svc, m, _ := binaryHost(t, effecttest.Result{Out: []byte("aaa  /usr/local/bin/ws\n")})
	started(t, svc)
	if called(m.Calls, "run incus file push") >= 0 {
		t.Errorf("calls = %q, want no push", m.Calls)
	}
}

// The push goes beside the fork's ws and moves over it, so a command there never runs half a file.
func TestBinaryPushGoesBesideThenMoves(t *testing.T) {
	t.Parallel()
	svc, m, _ := binaryHost(t, effecttest.Result{Out: []byte("bbb  /usr/local/bin/ws\n")})
	started(t, svc)
	push, move := called(m.Calls, "run "+pushLine), called(m.Calls, "stream "+moveLine)
	if push < 0 || move < push {
		t.Errorf("calls = %q, want the push, then the move", m.Calls)
	}
}

// A failed push leaves the start whole, and the journal says why.
func TestBinaryPushFailureOnlyLogs(t *testing.T) {
	t.Parallel()
	svc, m, logs := binaryHost(t, effecttest.Result{Out: []byte("bbb  /usr/local/bin/ws\n")})
	m.Results[pushLine] = effecttest.Result{Err: effecttest.ExitError(1)}
	started(t, svc)
	if len(*logs) != 1 || !strings.Contains((*logs)[0], "the host's ws is not in a-1") {
		t.Errorf("logs = %q", *logs)
	}
}

// A reload pushes into the forks that run, and leaves a stopped one to its start.
func TestReloadPushesIntoRunningForksAlone(t *testing.T) {
	t.Parallel()
	svc, m, _ := binaryHost(t, effecttest.Result{Out: []byte("bbb  /usr/local/bin/ws\n")})
	svc.reconcileParts(t.Context())
	stopped := slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, "a-2") })
	if called(m.Calls, "run "+pushLine) < 0 || stopped {
		t.Errorf("calls = %q, want a-1's push and nothing of a-2", m.Calls)
	}
}

// The part pushes the binary alone: no values file and no setup.
func TestBinaryPushesNoValuesAndRunsNoSetup(t *testing.T) {
	t.Parallel()
	svc, m, _ := binaryHost(t, effecttest.Result{Out: []byte("bbb  /usr/local/bin/ws\n")})
	started(t, svc)
	svc.reconcileParts(t.Context())
	for _, c := range m.Calls {
		if strings.Contains(c, "values") || strings.Contains(c, "setup") || strings.Contains(c, "/etc/ws") {
			t.Errorf("call %q, want the binary's alone", c)
		}
	}
}

// The service reconciles the parts at each reload, but a check's. A start's reconcile is the
// follower's, as its stream begins, which this host's machine plays none of.
func TestStartAndReloadReconcileTheParts(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a")
	ran := make(chan struct{}, 4)
	h.svc.Parts = []Part{{Name: "probe", Reconcile: func(context.Context, *Tree) error { ran <- struct{}{}; return nil }}}
	h.run(t)
	h.svc.reconcileParts(t.Context())
	for _, check := range []bool{true, false} {
		if _, err := h.svc.Reload(t.Context(), check); err != nil {
			t.Fatal(err)
		}
	}
	for n := range 2 {
		select {
		case <-ran:
		case <-time.After(5 * time.Second):
			t.Fatalf("reconciled %d times, want the start's and the reload's", n)
		}
	}
	select {
	case <-ran:
		t.Error("reconciled a third time, want none for the check")
	case <-time.After(50 * time.Millisecond):
	}
}

// A fork whose sum writes without end costs the service no more than the cap, as its programs are
// the guest's.
func TestBinarySumKeepsTheCap(t *testing.T) {
	t.Parallel()
	svc, m, _ := binaryHost(t, effecttest.Result{})
	kept := false
	m.Streamers = map[string]effecttest.Streamer{forkSumLine: func(_ context.Context, spec effect.StreamSpec) (int, error) {
		for range 4 {
			_, _ = spec.Stdout.Write(bytes.Repeat([]byte("b"), outputCap))
		}
		c, ok := spec.Stdout.(*capped)
		kept = ok && len(c.buf) <= outputCap
		return 0, nil
	}}
	started(t, svc)
	if !kept {
		t.Error("the fork's sum is kept whole, want its first outputCap bytes")
	}
}

// A fork whose sum hangs at a reload holds up no other fork's start.
func TestOneForksPushHoldsUpNoOther(t *testing.T) {
	t.Parallel()
	svc, m, _ := binaryHost(t, effecttest.Result{})
	hung, release, reconciled := make(chan struct{}), make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(release); <-reconciled })
	m.Streamers = map[string]effecttest.Streamer{forkSumLine: func(context.Context, effect.StreamSpec) (int, error) {
		close(hung)
		<-release
		return 0, nil
	}}
	m.Results[strings.Replace(forkSumLine, "a-1", "a-2", 1)] = effecttest.Result{Out: []byte("aaa  /usr/local/bin/ws\n")}
	go func() {
		defer close(reconciled)
		svc.reconcileParts(context.WithoutCancel(t.Context()))
	}()
	<-hung
	done := make(chan error, 1)
	go func() { done <- svc.Parts[0].Started(t.Context(), Fork{Name: "a-2"}) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a-2's start waits on a-1's push")
	}
}

// A reload replies before its pushes end, so that a fork whose sum hangs holds up no reload.
func TestReloadRepliesBeforeItsPushes(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a")
	h.svc.Parts = []Part{binaryPart(h.svc)}
	h.m.Results[hostSumLine] = effecttest.Result{Out: []byte("aaa  /usr/local/bin/ws\n")}
	for _, f := range []string{"a-1-1", "b-1"} {
		h.m.Results[strings.Replace(forkSumLine, "a-1", f, 1)] = effecttest.Result{Out: []byte("aaa  /usr/local/bin/ws\n")}
	}
	release := make(chan struct{})
	h.m.Streamers = map[string]effecttest.Streamer{forkSumLine: func(ctx context.Context, spec effect.StreamSpec) (int, error) {
		select {
		case <-release:
		case <-ctx.Done():
		}
		_, _ = spec.Stdout.Write([]byte("aaa  /usr/local/bin/ws\n"))
		return 0, nil
	}}
	h.run(t)
	t.Cleanup(func() { close(release) })
	replied := make(chan error, 1)
	go func() {
		_, err := h.svc.Reload(t.Context(), false)
		replied <- err
	}()
	select {
	case err := <-replied:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the reload waits on a-1's hung sum")
	}
}

// A stop waits for a reload's push into the fork, so that the push never lands in a stopped one.
func TestStopWaitsForAReloadsPush(t *testing.T) {
	t.Parallel()
	svc, m, _ := binaryHost(t, effecttest.Result{})
	hung, release, reconciled := make(chan struct{}), make(chan struct{}), make(chan struct{})
	m.Streamers = map[string]effecttest.Streamer{forkSumLine: func(_ context.Context, spec effect.StreamSpec) (int, error) {
		close(hung)
		<-release
		_, _ = spec.Stdout.Write([]byte("bbb  /usr/local/bin/ws\n"))
		return 0, nil
	}}
	m.Results["incus stop --timeout 30 a-1"] = effecttest.Result{}
	go func() {
		defer close(reconciled)
		svc.reconcileParts(context.WithoutCancel(t.Context()))
	}()
	<-hung
	stopped := make(chan error, 1)
	go func() {
		_, err := svc.StopFork(t.Context(), wire.StopRequest{Name: "a-1", Force: true})
		stopped <- err
	}()
	select {
	case err := <-stopped:
		close(release)
		<-reconciled
		t.Fatalf("the stop ran beside the reload's push: %v, calls = %q", err, m.Calls)
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	<-reconciled
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	if move, stop := called(m.Calls, "stream "+moveLine), called(m.Calls, "run incus stop --timeout 30 a-1"); move < 0 || stop < move {
		t.Errorf("calls = %q, want the move, then the stop", m.Calls)
	}
}

// A delete's reconcile runs off the stream of events, so that a push that waits on a running
// fork's lock holds up no later event. The deletes of a prune share two reconciles at most.
func TestDeleteEventsWaitOnNoForksLock(t *testing.T) {
	t.Parallel()
	svc, m, _ := binaryHost(t, effecttest.Result{Out: []byte("bbb  /usr/local/bin/ws\n")})
	c := &counting{}
	svc.Parts = append(svc.Parts, c.part())
	unlock := svc.forkLocks.Lock("a-1")
	done := make(chan struct{})
	go func() {
		defer close(done)
		for _, f := range []string{"a-3", "a-4", "a-5"} {
			svc.event(t.Context(), eventLine("instance-deleted", f))
		}
	}()
	select {
	case <-done:
		unlock()
	case <-time.After(2 * time.Second):
		unlock()
		<-done
		t.Error("the delete's event waits on a-1's lock")
	}
	svc.wg.Wait()
	if _, n := c.seen(); called(m.Calls, "run "+pushLine) < 0 || n < 1 || n > 2 {
		t.Errorf("calls = %q, reconciled %d times, want a-1's push and one or two reconciles", m.Calls, n)
	}
}
