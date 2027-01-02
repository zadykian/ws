package cli

import (
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

func TestSignozRefusesANonRoot(t *testing.T) {
	t.Parallel()
	for _, cmd := range []string{"password", "sync"} {
		p := fakeProcess()
		p.Euid = 1000
		status, _, stderr := runWs(p, "", "ubuntu", "host", "signoz", cmd, "--check")
		if want := "ws ubuntu host signoz " + cmd + ": run it as root\n"; status != 1 || stderr != want {
			t.Errorf("%s: status = %d, stderr = %q", cmd, status, stderr)
		}
	}
}

// rootProcess is fakeProcess run as root.
func rootProcess() enginecli.Env {
	p := fakeProcess()
	p.Euid = 0
	return p
}

func TestSignozPasswordCheckFailsWhereItWouldWrite(t *testing.T) {
	t.Parallel()
	p := rootProcess()
	m := p.Machine.(*effecttest.Machine)
	m.Dirs["/opt/signoz"] = 0o755
	status, _, stderr := runWs(p, "", "ubuntu", "host", "signoz", "password", "--check")
	if status != 1 || stderr != "ws ubuntu host signoz password: signoz password: generate the root user's password\n"+
		"ws ubuntu host signoz password: changes are due\n" {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
	if _, ok := m.Files["/opt/signoz/root.env"]; ok {
		t.Error("--check wrote root.env")
	}
}

func TestSignozPasswordWritesOnce(t *testing.T) {
	t.Parallel()
	p := rootProcess()
	m := p.Machine.(*effecttest.Machine)
	m.Dirs["/opt/signoz"] = 0o755
	if status, _, stderr := runWs(p, "", "ubuntu", "host", "signoz", "password"); status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
	first := string(m.Files["/opt/signoz/root.env"])
	if first == "" || m.Modes["/opt/signoz/root.env"] != 0o600 {
		t.Fatalf("root.env = %q, mode %o; want a password, 600", first, m.Modes["/opt/signoz/root.env"])
	}
	for _, args := range [][]string{{"password", "--check"}, {"password"}} {
		if status, _, stderr := runWs(p, "", append([]string{"ubuntu", "host", "signoz"}, args...)...); status != 0 || stderr != "" {
			t.Errorf("%q: status = %d, stderr = %q; want nothing to do", args, status, stderr)
		}
	}
	if string(m.Files["/opt/signoz/root.env"]) != first {
		t.Error("a second run replaced the password")
	}
}
