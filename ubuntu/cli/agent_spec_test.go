package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
)

// agentUnits are the agent role's units, in their order.
var agentUnits = []string{"file/agent-socket", "file/agent-service-tpm", "file/agent-service-key",
	"service/host-agent-tpm", "service/host-agent-key", "guard/tpm-lockout", "state/agent-keys"}

func TestTheAgentsKeysComeBeforeTheGuests(t *testing.T) {
	names := kind.Names(hostTunnelUnits(t, tunnelMachine()))
	at := func(name string) int { return slices.Index(names, name) }
	order := append([]string{"state/tunnel-guest-ufw"}, append(slices.Clone(agentUnits), "state/incus-guests")...)
	for i := 1; i < len(order); i++ {
		if at(order[i-1]) < 0 || at(order[i]) < at(order[i-1]) {
			t.Fatalf("units %q, want %s before %s", names, order[i-1], order[i])
		}
	}
}

func TestTheFactTPMPicksEachServicesForm(t *testing.T) {
	for _, tpm := range []bool{false, true} {
		m := tunnelMachine()
		m.Dirs["/etc/systemd/system"] = 0o755
		if tpm {
			m.Files[kind.TPMDevice] = nil
		}
		units := hostTunnelUnits(t, m)
		applyUnit(t, units, "file/agent-service-tpm")
		applyUnit(t, units, "file/agent-service-key")
		service := string(m.Files["/etc/systemd/system/ws-agent@.service"])
		want := map[bool]string{false: "ExecStart=/usr/local/bin/ws ubuntu host agent serve sign --comment %i",
			true: "ExecStart=/usr/bin/ssh-tpm-agent --key-dir /var/lib/ws/keys/guests/%i"}[tpm]
		if !strings.Contains(service, want+"\n") {
			t.Errorf("TPM %v: the service\n%s\nwant %q", tpm, service, want)
		}
	}
}

func TestTheLockoutGuardRunsWhereATPMIs(t *testing.T) {
	m := tunnelMachine()
	m.Files[kind.TPMDevice] = nil
	m.Results[selfPath+" ubuntu host tpm lockout"] = effecttest.Result{}
	applyUnit(t, hostTunnelUnits(t, m), "guard/tpm-lockout")
	if !slices.Contains(m.Calls, "root "+selfPath+" ubuntu host tpm lockout") {
		t.Errorf("calls %q, want the lockout's check", m.Calls)
	}
	m = tunnelMachine()
	applyUnit(t, hostTunnelUnits(t, m), "guard/tpm-lockout")
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, "tpm lockout") }) {
		t.Errorf("calls %q, want no check with no TPM", m.Calls)
	}
}
