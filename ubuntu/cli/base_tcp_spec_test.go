package cli

import (
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
)

// base's units that raise the host's TCP timers, so that a sleeping Mac's ssh session lives on.

// A guest's session rides the host's socket, so a guest keeps the kernel's defaults.
func TestBaseTCPOnAHostAlone(t *testing.T) {
	t.Parallel()
	for side, want := range map[string]bool{"host": true, "guest": false} {
		units, _ := baseUnits(t, side, effecttest.NewMachine(), &effecttest.Units{})
		for _, name := range []string{"file/base-tcp", "service/base-tcp"} {
			if got := slices.Contains(kind.Names(units), name); got != want {
				t.Errorf("a %s loads %s: %v, want %v", side, name, got, want)
			}
		}
	}
}
