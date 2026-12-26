package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
)

// sshAgentUnits are the sshagent role's units, in their order.
var sshAgentUnits = []string{"file/sshagent-socket", "file/sshagent-service-tpm", "file/sshagent-service-key",
	"service/sshagent-host-tpm", "service/sshagent-host-key", "guard/sshagent-lockout", "state/sshagent-keys"}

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

func TestTheFactTPMPicksEachServicesForm(t *testing.T) {
	t.Parallel()
	for _, tpm := range []bool{false, true} {
		m := effecttest.NewMachine()
		m.Dirs["/etc/systemd/system"] = 0o755
		if tpm {
			m.Files[kind.TPMDevice] = nil
		}
		units := agentUnits(t, m)
		applyUnit(t, units, "file/sshagent-service-tpm")
		applyUnit(t, units, "file/sshagent-service-key")
		service := string(m.Files["/etc/systemd/system/ws-ssh-agent@.service"])
		want := map[bool]string{false: "ExecStart=/usr/local/bin/ws ubuntu host sshagent serve sign --comment %i",
			true: "ExecStart=/usr/local/bin/ws ubuntu host sshagent serve-tpm /var/lib/ws/keys/guests/%i"}[tpm]
		if !strings.Contains(service, want+"\n") {
			t.Errorf("TPM %v: the service\n%s\nwant %q", tpm, service, want)
		}
	}
}

func TestTheLockoutGuardRunsWhereATPMIs(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[kind.TPMDevice] = nil
	m.Results[selfPath+" ubuntu host tpm lockout"] = effecttest.Result{}
	applyUnit(t, agentUnits(t, m), "guard/sshagent-lockout")
	if !slices.Contains(m.Calls, "root "+selfPath+" ubuntu host tpm lockout") {
		t.Errorf("calls %q, want the lockout's check", m.Calls)
	}
	m = effecttest.NewMachine()
	applyUnit(t, agentUnits(t, m), "guard/sshagent-lockout")
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, "tpm lockout") }) {
		t.Errorf("calls %q, want no check with no TPM", m.Calls)
	}
}
