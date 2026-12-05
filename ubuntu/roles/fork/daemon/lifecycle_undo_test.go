package daemon

import (
	"errors"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
)

// A create that fails at any step leaves no instance, directory or listener.
func TestFailedCreateLeavesNoInstanceVolumeOrDirectory(t *testing.T) {
	for name, tc := range map[string]struct {
		fail     string
		copyErr  error
		instance bool
	}{
		"the copy":       {copyErr: errors.New("no room")},
		"the machine-id": {fail: "incus file push --uid 0 --gid 0 --mode 0444 - a-2/etc/machine-id", instance: true},
	} {
		svc, m, f := lifecycleHost(t)
		copyResults(t, m)
		m.copyErr = tc.copyErr
		if tc.fail != "" {
			m.Results[tc.fail] = effecttest.Result{Err: errors.New("refused")}
		}
		if err := svc.Copy(t.Context(), nodeOf(guestA()), forkOf); err == nil {
			t.Errorf("%s fails: the create gave no error", name)
		}
		if deleted := called(m.Calls, "run incus delete --force a-2") >= 0; deleted != tc.instance {
			t.Errorf("%s fails: deleted %v, calls %q", name, deleted, m.Calls)
		}
		for _, want := range []string{"run rm -rf -- /run/ws/guests/a-2"} {
			if called(m.Calls, want) < 0 {
				t.Errorf("%s fails: no %q in %q", name, want, m.Calls)
			}
		}
		svc.mu.Lock()
		_, held := svc.attached["a-2"]
		svc.mu.Unlock()
		if path := forkDir(svc) + "/fork.sock"; held || (f.open[path] != nil && !f.isClosed(path)) {
			t.Errorf("%s fails: the listener stays", name)
		}
	}
}

// A guest's launch may take the fork's id while the copy runs: the create then fails and undoes
// the fork.
func TestIDTakenDuringTheCopyFails(t *testing.T) {
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	b := Instance{Name: "b", Status: "Running", Profiles: []string{"ws"}, Config: map[string]string{KeyID: "900007"}}
	fork := Instance{Name: "a-2", Status: "Stopped", Profiles: []string{handles.ForkProfile}, Config: map[string]string{KeyID: "900007", KeyParent: "a"}}
	m.after = instanceList(t, guestA(), b, fork)
	if err := svc.Copy(t.Context(), nodeOf(guestA()), forkOf); err == nil {
		t.Fatal("the create of an id that b holds went well")
	}
	if called(m.Calls, "run incus delete --force a-2") < 0 || slices.Contains(m.Calls, "run incus delete --force b") {
		t.Errorf("calls = %q, want a-2 deleted and b left", m.Calls)
	}
}
