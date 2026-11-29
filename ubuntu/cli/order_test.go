package cli

import (
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
)

// before fails the test where a unit of first does not run ahead of every unit of then, in the
// host's order. SigNoz's units are the host's alone.
func before(t *testing.T, first string, then ...string) {
	names := specLines(t, "host", sideValues(t)["host"])
	i := slices.Index(names, first)
	for _, n := range then {
		if j := slices.Index(names, n); i < 0 || j < 0 || i > j {
			t.Errorf("%s at %d, %s at %d; want %s first", first, i, n, j, first)
		}
	}
}

// The collector's units run after signoz's units, so that SigNoz's retention is set before the
// collector sends.
func TestOtelcolRunsAfterSignoz(t *testing.T) {
	before(t, "state/signoz-password", "deb/otelcol")
	before(t, "state/signoz-sync", "deb/otelcol")
	before(t, "deb/otelcol", "service/otelcol")
}

// A read takes a unit as pending where a unit it waits on, by its chain of after, has changes. The
// host's collector starts after SigNoz's sync, so its chain holds it. A guest loads no unit of
// SigNoz's, and its chain holds the .deb alone.
func TestOtelcolWaitsOnSignozOnTheHost(t *testing.T) {
	for side, v := range sideValues(t) {
		e := kind.Env{M: effecttest.NewMachine(), U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: v, Side: side, Self: selfPath}
		chain, err := kind.Closure(loadSpecs(t, e), []string{"service/otelcol"})
		if err != nil {
			t.Fatal(err)
		}
		names := kind.Names(chain)
		if !slices.Contains(names, "deb/otelcol") || slices.Contains(names, "state/signoz-sync") != (side == "host") {
			t.Errorf("the %s's service/otelcol: its chain is %q", side, names)
		}
	}
}

// SigNoz's project runs on the system's daemon, which docker's units set up.
func TestSignozRunsAfterDocker(t *testing.T) {
	before(t, "service/docker", "compose/signoz")
}

// signoz's units run in order: the password, the project, then the sync.
func TestSignozUnitsRunInOrder(t *testing.T) {
	before(t, "state/signoz-password", "compose/signoz")
	before(t, "compose/signoz", "state/signoz-sync")
}
