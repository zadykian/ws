package daemon

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// Each part's Stopped hook runs past one that fails. They run after a stop, and after a start that
// left the fork stopped.
func TestAFailedStopOrStartRunsEveryStoppedHook(t *testing.T) {
	var ran []string
	first := Part{Name: "first", Stopped: func(context.Context, Fork) error { ran = append(ran, "first"); return errors.New("nft refused") }}
	second := Part{Name: "second", Stopped: func(context.Context, Fork) error { ran = append(ran, "second"); return nil }}
	svc, m, _ := lifecycleHost(t)
	svc.Parts = []Part{first, second}
	startResults(t, m, "10.99.0.50")
	if err := svc.Stop(t.Context(), forkOf); err == nil || !slices.Equal(ran, []string{"first", "second"}) {
		t.Errorf("Stop = %v, hooks = %q, want its failure and both hooks", err, ran)
	}
	ran = nil
	m.Results["incus start a-2"] = effecttest.Result{Err: effecttest.ExitError(1)}
	if err := svc.Start(t.Context(), forkOf); err == nil || !slices.Equal(ran, []string{"first", "second"}) {
		t.Errorf("Start = %v, hooks = %q, want its failure and both hooks", err, ran)
	}
}
