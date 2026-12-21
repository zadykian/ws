package daemon

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
)

// The values refuse a guest named as a fork, but an instance made by hand with incus may take the
// fork's name during the copy. The undo of the failed create leaves it, its volume and directory.
func TestFailedCreateLeavesAnInstanceThatItDidNotMake(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	m.copyErr = errors.New("the instance a-2 already exists")
	guest := Instance{Name: "a-2", Status: "Running", Profiles: []string{"ws"}, Config: map[string]string{KeyID: "900002"}}
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), guest)}
	if err := svc.Copy(t.Context(), nodeOf(guestA()), nodeOf(guestA()), forkOf); err == nil {
		t.Fatal("a failed copy gave no error")
	}
	for _, gone := range []string{"run incus delete", "run rm -rf", "run incus storage volume delete"} {
		if called(m.Calls, gone) >= 0 {
			t.Errorf("calls = %q, want no %q of the instance a-2", m.Calls, gone)
		}
	}
}

// A reload that attached the fork after its copy leaves no second listener open beside the one
// that the create opens.
func TestListenReplacesTheListenerOfAReload(t *testing.T) {
	t.Parallel()
	svc, m, f := lifecycleHost(t)
	fork := Instance{Name: "a-2", Status: "Stopped", Profiles: []string{handles.ForkProfile}, Config: map[string]string{KeyID: "900007", KeyParent: "a"}}
	svc.reconcile(treeOf(t, instanceList(t, fork)), true)
	path := forkDir(svc) + "/fork.sock"
	first := f.open[path]
	if first == nil || m.Dirs[forkDir(svc)] == 0 {
		t.Fatalf("the reload opened no listener of a-2: %v", f.paths)
	}
	// A leaked listener would hold the service's stop: close it after the test.
	t.Cleanup(func() { _ = first.Close() })
	if err := svc.listen(forkOf); err != nil {
		t.Fatal(err)
	}
	select {
	case <-first.closed:
	default:
		t.Error("the reload's listener of a-2 stays open beside the create's")
	}
}

// stalled is a machine whose next incus list waits for release, as a slow Incus does.
type stalled struct {
	*effecttest.Machine
	listing, release chan struct{}
}

func (s *stalled) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if name+" "+args[0] == "incus list" && s.listing != nil {
		close(s.listing)
		s.listing = nil
		<-s.release
	}
	return s.Machine.Run(ctx, name, args...)
}

// A reload that read the instances before a copy landed does not close the listener that the
// create opened after the read.
func TestAReloadReadBeforeTheCopyLeavesTheForksListener(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t)}
	slow := &stalled{Machine: m.Machine, listing: make(chan struct{}), release: make(chan struct{})}
	svc.reader.M = slow
	listing := slow.listing
	reloaded := make(chan error, 1)
	go func() {
		_, err := svc.Reload(context.Background(), false)
		reloaded <- err
	}()
	<-listing
	listened := make(chan error, 1)
	go func() { listened <- svc.listen(forkOf) }()
	// The create's listen waits for the reload, or, with nothing to keep them apart, ends first.
	select {
	case err := <-listened:
		listened <- err
	case <-time.After(100 * time.Millisecond):
	}
	close(slow.release)
	if err := <-reloaded; err != nil {
		t.Fatal(err)
	}
	if err := <-listened; err != nil {
		t.Fatal(err)
	}
	svc.mu.Lock()
	_, held := svc.attached["a-2"]
	svc.mu.Unlock()
	if !held {
		t.Error("a reload of a read before the copy closed the fork's listener")
	}
}
