package vm_test

import (
	"errors"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/internal/vm"
)

func TestPresentIsTheHypervisorBit(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		result effecttest.Result
		want   bool
	}{
		"one":       {effecttest.Result{Out: []byte("1\n")}, true},
		"zero":      {effecttest.Result{Out: []byte("0\n")}, false},
		"empty":     {effecttest.Result{}, false},
		"a failure": {effecttest.Result{Out: []byte("1\n"), Err: errors.New("exit status 1")}, false},
	} {
		m := effecttest.NewMachine()
		m.Results["sysctl -n kern.hv_vmm_present"] = tc.result
		if got := vm.Present(t.Context(), m); got != tc.want {
			t.Errorf("%s: Present = %v; want %v", name, got, tc.want)
		}
	}
}
