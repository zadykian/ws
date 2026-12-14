package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/ubuntu/values"
)

// vpnValues is the env of the secrets task's run with the VPN's plain values, made up.
func vpnValues(dns, domains, floors string) map[string]string {
	return map[string]string{"MISE_TASK_NAME": secretsTask,
		ikewardinstall.DNSVar: dns, ikewardinstall.DomainsVar: domains, ikewardinstall.FloorsVar: floors}
}

func TestIkewardValuesWritesTheFileRootsAlone(t *testing.T) {
	m := ikewardMachine()
	m.Files[hostVars] = []byte("---\n")
	status, stdout, stderr := runIkeward(m, vpnValues("10.20.0.53", "example.internal corp.example", "10.20.0.0/16 198.51.100.0/24"), "values")
	if status != 0 {
		t.Fatalf("status = %d, stderr %q", status, stderr)
	}
	want := "WS_VPN_DNS: 10.20.0.53\nWS_VPN_DOMAINS: [example.internal, corp.example]\nWS_VPN_FLOORS: [10.20.0.0/16, 198.51.100.0/24]\n"
	if text := string(m.Files[values.VPNFile]); !strings.HasPrefix(text, "# Written by") || !strings.HasSuffix(text, want) {
		t.Errorf("%s = %q, want the header and %q", values.VPNFile, text, want)
	}
	if mode := m.Modes[values.VPNFile]; mode != 0o600 {
		t.Errorf("mode %o, want 0600", mode)
	}
	if out := stdout + stderr; strings.Contains(out, "10.20") || strings.Contains(out, "example.internal") {
		t.Errorf("the output quotes a value: %q", out)
	}
	if status, _, stderr := runIkeward(m, vpnValues("10.20.0.53", "example.internal corp.example", "10.20.0.0/16 198.51.100.0/24"), "values", "--plan"); status != 0 || stderr != "" {
		t.Errorf("the second plan: status %d, stderr %q; want nothing due", status, stderr)
	}
}

// A plan writes nothing and exits 2 where the file would change. A run outside the task keeps the
// file, and empty values remove it.
func TestIkewardValuesPlansKeepsAndRemoves(t *testing.T) {
	m := ikewardMachine()
	m.Files[hostVars] = []byte("---\n")
	m.Files[values.VPNFile] = []byte("WS_VPN_DNS: 10.20.0.53\n")
	was := string(m.Files[values.VPNFile])
	if status, _, stderr := runIkeward(m, vpnValues("10.20.0.53", "", "10.20.0.0/16"), "values", "--plan"); status != 2 || !strings.Contains(stderr, values.VPNFile) {
		t.Errorf("plan: status %d, stderr %q; want 2 and the file", status, stderr)
	}
	if string(m.Files[values.VPNFile]) != was {
		t.Error("the plan changed the file")
	}
	if status, _, stderr := runIkeward(m, map[string]string{ikewardinstall.DNSVar: ""}, "values"); status != 0 || string(m.Files[values.VPNFile]) != was {
		t.Errorf("outside the task: status %d, stderr %q; want the file kept", status, stderr)
	}
	if status, _, stderr := runIkeward(m, vpnValues("", "", ""), "values"); status != 0 {
		t.Fatalf("empty: status %d, stderr %q", status, stderr)
	}
	if _, held := m.Files[values.VPNFile]; held {
		t.Error("empty values kept the file")
	}
}

func TestIkewardValuesRefusesWithNoValue(t *testing.T) {
	for _, tc := range []struct {
		name, dns, domains, floors, says string
	}{
		{"a resolver outside the floors", "10.30.0.53", "example.internal", "10.20.0.0/16", "WS_VPN_DNS lies in no range"},
		{"a resolver with no floor", "10.30.0.53", "", "", "WS_VPN_DNS lies in no range"},
		{"a floor over the tailnet", "", "", "100.100.0.0/16", "overlaps the tailnet's range"},
		{"a floor over the slots", "", "", "10.99.0.0/16", "overlaps the hosts' slots"},
		{"a floor that is no range", "", "", "10.40.0.0", "WS_VPN_FLOORS holds a range that is no IPv4 range"},
		{"a domain of the wrong form", "", "-bad-.example", "", "WS_VPN_DOMAINS holds a name"},
	} {
		m := ikewardMachine()
		m.Files[hostVars] = []byte("---\n")
		was := string(m.Files[values.VPNFile])
		status, stdout, stderr := runIkeward(m, vpnValues(tc.dns, tc.domains, tc.floors), "values")
		if status != 1 || !strings.Contains(stderr, tc.says) {
			t.Errorf("%s: status %d, stderr %q; want 1 and %q", tc.name, status, stderr, tc.says)
		}
		for _, v := range []string{tc.dns, tc.domains, tc.floors} {
			if v != "" && strings.Contains(stdout+stderr, v) {
				t.Errorf("%s: the output quotes %q", tc.name, v)
			}
		}
		if got := string(m.Files[values.VPNFile]); got != was {
			t.Errorf("%s: the refusal changed the file to %q", tc.name, got)
		}
	}
}
