package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/values"
)

func TestIkewardStatusExitsWithIkewardsStatusAndPrintsTheReport(t *testing.T) {
	for _, c := range []struct {
		name string
		vpn  error
		tier string
		want int
	}{
		{"on", nil, "none", 0},
		{"neither", exitError(1), "none", 1},
	} {
		p, m := switchFixture(c.tier)
		m.Results[ikewardStatus] = effecttest.Result{Err: c.vpn}
		status, stdout, stderr := runWs(p, "macos", "ikeward", "status")
		if status != c.want || !strings.Contains(stdout, "ikeward: ") || stderr != "" {
			t.Errorf("%s: status = %d, stdout = %q, stderr = %q, want %d and the report", c.name, status, stdout, stderr, c.want)
		}
		if slices.Contains(m.Calls, "root "+ikewardOn) || slices.Contains(m.Calls, "root "+ikewardOff) {
			t.Errorf("%s: calls = %q, want a reading alone", c.name, m.Calls)
		}
	}
}

func TestIkewardStatusExitsOneWhereIkewardIsOffAndADaemonYields(t *testing.T) {
	p, m := switchFixture("none")
	m.Results[ikewardStatus] = effecttest.Result{Err: exitError(5)}
	status, stdout, stderr := runWs(p, "macos", "ikeward", "status")
	if status != 1 || !strings.Contains(stdout, "warning: ikeward is off, and the tunnel daemon of lab yields") || stderr != "" {
		t.Errorf("status = %d, stdout = %q, stderr = %q, want 1 and the warning, though ikeward gives 5", status, stdout, stderr)
	}
}

func TestIkewardStatusRefusesAServerThatNamedHoldsNoKeys(t *testing.T) {
	for name, server := range map[string]string{"an unknown server": "nope", "a server with no keys": "lab"} {
		p, m := switchFixture("none")
		if server == "lab" {
			m.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text("WS_SLOT", "1"))
		}
		m.Results[ikewardStatus] = effecttest.Result{}
		status, stdout, stderr := runWs(p, "macos", "ikeward", "status", "--server", server)
		if status != 1 || stderr == "" || stdout != "" || slices.Contains(m.Calls, "root "+ikewardStatus) {
			t.Errorf("%s: status = %d, stdout = %q, stderr = %q, calls = %q, want a refusal before sudo",
				name, status, stdout, stderr, m.Calls)
		}
	}
}

func TestIkewardStatusExitsFiveWhereOffAndNothingYields(t *testing.T) {
	p, m := switchFixture("none")
	m.Results[ikewardStatus] = effecttest.Result{Err: exitError(5)}
	m.Files["/var/run/ws-tunnel.lab.state"] = []byte("tier=none\nyielded=\n")
	status, stdout, stderr := runWs(p, "macos", "ikeward", "status")
	if status != 5 || !strings.Contains(stdout, "ikeward: off") || stderr != "" {
		t.Errorf("status = %d, stdout = %q, stderr = %q, want 5 and no word on stderr", status, stdout, stderr)
	}
}

func TestIkewardStatusWarnsWhileOnWhereTheKeysServerAnswers(t *testing.T) {
	p, m := switchFixture("lan")
	m.Results[ikewardStatus] = effecttest.Result{}
	status, stdout, _ := runWs(p, "macos", "ikeward", "status")
	if status != 1 || !strings.Contains(stdout, "warning: lab answers by its lan path") {
		t.Errorf("status = %d, stdout = %q, want 1 and the warning", status, stdout)
	}
}

func TestIkewardStatusReadsWhereNoServerHoldsTheKeys(t *testing.T) {
	p, m := switchFixture("none")
	m.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text("WS_SLOT", "1"))
	m.Results[ikewardStatus] = effecttest.Result{}
	status, stdout, _ := runWs(p, "macos", "ikeward", "status")
	if status != 0 || !strings.Contains(stdout, "guard: not read: ") || !strings.Contains(stdout, ikewardKeys) {
		t.Errorf("status = %d, stdout = %q, want 0 and the guard not read", status, stdout)
	}
}
