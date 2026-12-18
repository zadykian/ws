package daemon

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// A stop keeps the guard's answer before Incus stops the fork, and stamps the stop after. A start
// stamps itself before Incus starts the fork.
func TestStopPhaseChecksAndStamps(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	svc.Parts = []Part{guardPart(svc)}
	startResults(t, m, "10.99.0.50")
	if err := svc.Stop(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	answer, stop, stamp := called(m.Calls, "run incus config set a-2 "+KeyGuard+`={"at":"2026-12-05T11:00:00Z","clean":true}`),
		called(m.Calls, "run incus stop --timeout 30 a-2"), called(m.Calls, "run incus config set a-2 "+KeyStopped+"=2026-12-05T11:00:00Z")
	if answer < 0 || stop < answer || stamp < stop {
		t.Errorf("calls = %q, want the answer, the stop, then its stamp", m.Calls)
	}
	m.Calls = nil
	if err := svc.Start(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if at := called(m.Calls, "run incus config set a-2 "+KeyStarted+"=2026-12-05T11:00:00Z"); at < 0 || at > called(m.Calls, "run incus start a-2") {
		t.Errorf("calls = %q, want the start stamped before Incus starts it", m.Calls)
	}
}

// A removal's stop keeps no answer, as the fork goes.
func TestRemovalKeepsNoAnswer(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	svc.Parts = []Part{guardPart(svc)}
	copyResults(t, m)
	startResults(t, m, "10.99.0.50")
	if err := svc.Remove(t.Context(), forkOf, true); err != nil {
		t.Fatal(err)
	}
	if called(m.Calls, "run incus config set a-2 "+KeyGuard) >= 0 || called(m.Calls, "run incus stop --timeout 30 a-2") < 0 {
		t.Errorf("calls = %q, want a stop and no answer", m.Calls)
	}
}

// A start that Incus made alone takes the guard's stamp, so no older clean answer holds.
func TestOutsideStartIsStamped(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	svc.Parts = []Part{guardPart(svc)}
	fork := addressed("a-2", "10.99.0.50")
	fork.Status = "Running"
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), fork)}
	svc.event(t.Context(), eventLine("instance-started", "a-2"))
	if called(m.Calls, "run incus config set a-2 "+KeyStarted+"=") < 0 {
		t.Errorf("calls = %q, want the start stamped", m.Calls)
	}
}
