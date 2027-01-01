package cli

import (
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
)

// sshAgentUnits are the sshagent role's units, in their order.
var sshAgentUnits = []string{"file/sshagent-socket", "file/sshagent-service", "service/sshagent-host", "state/sshagent-keys"}

// agentUnits loads the host's specs on m and returns their units in the order they run.
func agentUnits(t *testing.T, m *effecttest.Machine) []kind.Unit {
	units, _ := hostUnits(t, m, "---\n")
	return units
}

func TestTheAgentsKeysComeBeforeTheGuests(t *testing.T) {
	t.Parallel()
	names := kind.Names(agentUnits(t, effecttest.NewMachine()))
	at := func(name string) int { return slices.Index(names, name) }
	order := append([]string{"service/incus-guest-out"}, append(slices.Clone(sshAgentUnits), "state/incus-guests")...)
	for i := 1; i < len(order); i++ {
		if at(order[i-1]) < 0 || at(order[i]) < at(order[i-1]) {
			t.Fatalf("units %q, want %s before %s", names, order[i-1], order[i])
		}
	}
}
