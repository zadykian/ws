package cli

import (
	"errors"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	apportCheck = asRoot + "systemctl is-enabled apport.service"
	apportMask  = asRoot + "systemctl mask --now apport.service"
)

// apport's stop writes core and 0 back, so its mask runs before the restart that writes ws's
// values.
func TestBaseApportMaskedBeforeTheKernelsKeys(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[apportCheck] = effecttest.Result{Out: []byte("enabled\n")}
	m.Results[apportMask] = effecttest.Result{}
	units := loadHost(t, kind.Env{M: m}, values.DefaultHost())
	names := kind.Names(units)
	if a, k := slices.Index(names, "state/base-apport"), slices.Index(names, "service/base-kernel"); a < 0 || a > k {
		t.Errorf("order %q: want state/base-apport before service/base-kernel", names)
	}
	if got := applyUnit(t, units, "state/base-apport"); !slices.Equal(got, []string{"run systemctl mask --now apport.service as root"}) {
		t.Errorf("plan with apport enabled = %q, want its mask", got)
	}
	// is-enabled exits 1 on a masked unit, and on one that a mask made where none was installed.
	m.Results[apportCheck] = effecttest.Result{Out: []byte("masked\n"), Err: errors.New("exit status 1")}
	if got := applyUnit(t, units, "state/base-apport"); got != nil {
		t.Errorf("plan with apport masked = %q, want none", got)
	}
}
