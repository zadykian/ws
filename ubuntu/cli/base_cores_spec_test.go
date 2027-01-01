package cli

import (
	"errors"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

// base's units that turn cores off, on a host alone: a guest's core settings are its host's.

const (
	apportCheck = asRoot + "systemctl is-enabled apport.service"
	apportMask  = asRoot + "systemctl mask --now apport.service"
	limitCheck  = asRoot + "systemctl show --value --property=DefaultLimitCORE"
	limitReexec = asRoot + "systemctl daemon-reexec"
)

// coresUnits loads the host's specs on m and u, and returns their units in the order they run.
func coresUnits(t *testing.T, m effect.Machine, u *effecttest.Units) []kind.Unit {
	v, err := values.ParseHost(nil)
	if err != nil {
		t.Fatal(err)
	}
	return loadSpecs(t, kind.Env{M: m, U: u, Out: &effecttest.Out{}, Data: v, Side: "host", Self: selfPath})
}

// apport's stop writes core and 0 back, so its mask runs before the restart that writes ws's
// values.
func TestBaseApportMaskedBeforeTheCores(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[apportCheck] = effecttest.Result{Out: []byte("enabled\n")}
	m.Results[apportMask] = effecttest.Result{}
	units := coresUnits(t, m, &effecttest.Units{})
	names := kind.Names(units)
	if a, c := slices.Index(names, "state/base-apport"), slices.Index(names, "service/base-cores"); a < 0 || a > c {
		t.Errorf("order %q: want state/base-apport before service/base-cores", names)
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

func TestBaseCoreLimitTakesAReexec(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[limitCheck] = effecttest.Result{Out: []byte("infinity\n")}
	m.Results[limitReexec] = effecttest.Result{}
	units := coresUnits(t, m, &effecttest.Units{})
	if got := applyUnit(t, units, "state/base-core-limit"); !slices.Equal(got, []string{"run systemctl daemon-reexec as root"}) {
		t.Errorf("plan with no limit in force = %q, want the re-exec", got)
	}
	m.Results[limitCheck] = effecttest.Result{Out: []byte("0\n")}
	if got := applyUnit(t, units, "state/base-core-limit"); got != nil {
		t.Errorf("plan with the limit in force = %q, want none", got)
	}
}

func TestBaseCoresOnAHostAlone(t *testing.T) {
	t.Parallel()
	units, _ := baseUnits(t, "guest", effecttest.NewMachine(), &effecttest.Units{})
	for _, name := range []string{"file/base-cores", "file/base-core-limit", "state/base-core-limit", "state/base-apport", "service/base-cores"} {
		if slices.Contains(kind.Names(units), name) {
			t.Errorf("a guest loads %s, want it on a host alone", name)
		}
	}
}
