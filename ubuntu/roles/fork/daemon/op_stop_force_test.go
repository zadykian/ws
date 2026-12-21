package daemon

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// A fork that ends within the stop's 30 seconds is stopped once, and nothing is forced.
func TestStopWithinItsGraceForcesNothing(t *testing.T) {
	t.Parallel()
	svc, m := stopHost(t)
	listsAfter(m, "incus stop --timeout 30 a-1", instanceList(t, guestA(), forkNode("a-1", "a", "Stopped", 900002, 1, "")))
	var journal []string
	svc.Log = func(l string) { journal = append(journal, l) }
	if _, err := svc.StopFork(t.Context(), wire.StopRequest{Name: "a-1", Force: true}); err != nil {
		t.Fatalf("StopFork = %v", err)
	}
	if got, want := callsWith(m.Calls, "run incus stop "), []string{"--timeout 30 a-1"}; !slices.Equal(got, want) {
		t.Errorf("stops = %q, want %q", got, want)
	}
	if slices.ContainsFunc(journal, func(l string) bool { return strings.Contains(l, "forced") }) {
		t.Errorf("journal = %q, want no forced stop", journal)
	}
}

// A fork that still runs after the stop failed is stopped by force. The journal names the force,
// and the write of the stop follows it as it follows any stop.
func TestStopPastItsGraceIsForced(t *testing.T) {
	t.Parallel()
	svc, m := stopHost(t)
	m.Results["incus stop --timeout 30 a-1"] = effecttest.Result{Err: effecttest.ExitError(1)}
	m.Results["incus stop --force a-1"] = effecttest.Result{}
	listsAfter(m, "incus stop --force a-1", instanceList(t, guestA(), forkNode("a-1", "a", "Stopped", 900002, 1, "")))
	var journal []string
	svc.Log = func(l string) { journal = append(journal, l) }
	entry, err := svc.StopFork(t.Context(), wire.StopRequest{Name: "a-1", Force: true})
	if err != nil || entry.State != "stopped" {
		t.Errorf("StopFork = %+v, %v, want a-1 stopped", entry, err)
	}
	if got, want := callsWith(m.Calls, "run incus stop "), []string{"--timeout 30 a-1", "--force a-1"}; !slices.Equal(got, want) {
		t.Errorf("stops = %q, want %q", got, want)
	}
	if force, write := called(m.Calls, "run incus stop --force a-1"), called(m.Calls, "run "+stopWrite("a-1", forkOf.Born)); write < force {
		t.Errorf("calls = %q, want the stop written after the forced stop", m.Calls)
	}
	if logged := strings.Join(journal, "\n"); !strings.Contains(logged, "a-1 still runs after its stop failed, so the stop is forced") {
		t.Errorf("journal = %q, want the forced stop of a-1", journal)
	}
}

// A forced stop that fails too fails the stop with both errors, and writes nothing to the fork.
func TestStopWhoseForceFailsNamesBoth(t *testing.T) {
	t.Parallel()
	svc, m := stopHost(t)
	m.Results["incus stop --timeout 30 a-1"] = effecttest.Result{Err: effecttest.ExitError(1)}
	m.Results["incus stop --force a-1"] = effecttest.Result{Err: effecttest.ExitError(1)}
	_, err := svc.StopFork(t.Context(), wire.StopRequest{Name: "a-1", Force: true})
	if err == nil || !strings.Contains(err.Error(), "incus stop --timeout 30 a-1") || !strings.Contains(err.Error(), "incus stop --force a-1") {
		t.Errorf("StopFork = %v, want both stops' failures", err)
	}
	if called(m.Calls, "run incus config set a-1 ") >= 0 {
		t.Errorf("calls = %q, want no answer and no time of a stop", m.Calls)
	}
}

// A fork that ends between the list and the force is stopped, though Incus refuses the force: the
// stop succeeds and is written, and the journal names the refused force.
func TestStopWhoseForceFindsTheForkStopped(t *testing.T) {
	t.Parallel()
	svc, m := stopHost(t)
	m.Results["incus stop --timeout 30 a-1"] = effecttest.Result{Err: effecttest.ExitError(1)}
	m.Results["incus stop --force a-1"] = effecttest.Result{Err: effecttest.ExitError(1)}
	listsAfter(m, "incus stop --force a-1", instanceList(t, guestA(), forkNode("a-1", "a", "Stopped", 900002, 1, "")))
	var journal []string
	svc.Log = func(l string) { journal = append(journal, l) }
	entry, err := svc.StopFork(t.Context(), wire.StopRequest{Name: "a-1", Force: true})
	if err != nil || entry.State != "stopped" {
		t.Errorf("StopFork = %+v, %v, want a-1 stopped", entry, err)
	}
	if called(m.Calls, "run "+stopWrite("a-1", forkOf.Born)) < 0 {
		t.Errorf("calls = %q, want the stop written", m.Calls)
	}
	if logged := strings.Join(journal, "\n"); !strings.Contains(logged, "a-1 stopped, though its forced stop failed") {
		t.Errorf("journal = %q, want the refused force of a-1", journal)
	}
}
