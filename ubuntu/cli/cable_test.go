package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/ubuntu/values"
)

func TestCableCheckPassesWithoutAPort(t *testing.T) {
	t.Parallel()
	p, m := valuesProcess("---\n")
	if status, stdout, stderr := runWs(p, "", "ubuntu", "host", "cable", "check"); status != 0 || stdout != "" || stderr != "" {
		t.Errorf("status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
	want := []string{"read " + guestVars, "read " + values.VPNFile, "read /etc/ws/guests/main/values.yml", "read /etc/ws/guests/review/values.yml"}
	if !slices.Equal(m.Calls, want) {
		t.Errorf("calls %q, want the values', the VPN's and the default guests' alone: %q", m.Calls, want)
	}
}

func TestCableCheckNamesAMissingPort(t *testing.T) {
	t.Parallel()
	p, _ := valuesProcess("---\nWS_CABLE_INTERFACE: enp9s0\n")
	status, _, stderr := runWs(p, "", "ubuntu", "host", "cable", "check", "/etc/netplan/60-cable.yaml.ws-check")
	if status != 1 || !strings.Contains(stderr, "this machine has no interface enp9s0") {
		t.Errorf("status = %d, stderr %q", status, stderr)
	}
}

func TestCableCheckRefusesBadValues(t *testing.T) {
	t.Parallel()
	p, _ := valuesProcess("---\nWS_CABLE_INTERFACE: a&b\n")
	status, _, stderr := runWs(p, "", "ubuntu", "host", "cable", "check")
	if status != 1 || !strings.Contains(stderr, `WS_CABLE_INTERFACE "a&b" is not an interface's name`) {
		t.Errorf("status = %d, stderr %q", status, stderr)
	}
}

func TestCableReloadWithNothingDueRunsNothing(t *testing.T) {
	t.Parallel()
	p, m := valuesProcess("---\n")
	for _, args := range [][]string{{"--check"}, nil} {
		status, stdout, stderr := runWs(p, "", append([]string{"ubuntu", "host", "cable", "reload"}, args...)...)
		if status != 0 || stdout != "" || stderr != "" {
			t.Errorf("%q: status = %d, stdout %q, stderr %q", args, status, stdout, stderr)
		}
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "root ") }) {
		t.Errorf("calls %q, want no command", m.Calls)
	}
}

func TestCableReloadCheckFailsWhereDue(t *testing.T) {
	t.Parallel()
	p, m := valuesProcess("---\n")
	m.Files["/etc/netplan/60-cable.yaml"] = []byte("new\n")
	status, _, stderr := runWs(p, "", "ubuntu", "host", "cable", "reload", "--check")
	if status != 1 || !strings.Contains(stderr, "to do: write networkd's files from netplan's") {
		t.Errorf("status = %d, stderr %q", status, stderr)
	}
	if slices.Contains(m.Calls, "root netplan generate") {
		t.Errorf("--check ran netplan generate: %q", m.Calls)
	}
}
