package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/ubuntu/values"
)

// vpnValues is the env of the secrets task's run with a .p12 and the VPN's plain values, made up.
func vpnValues(dns, domains, floors string) map[string]string {
	return map[string]string{"MISE_TASK_NAME": secretsTask, ikewardinstall.P12Var: "cDEy",
		ikewardinstall.DNSVar: dns, ikewardinstall.DomainsVar: domains, ikewardinstall.FloorsVar: floors}
}

func TestIkewardValuesWritesTheFileRootsAlone(t *testing.T) {
	t.Parallel()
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
// file, and empty values remove it, as does an empty .p12 with no error.
func TestIkewardValuesPlansKeepsAndRemoves(t *testing.T) {
	t.Parallel()
	empty := vpnValues("", "", "")
	empty[ikewardinstall.P12Var] = ""
	for name, env := range map[string]map[string]string{
		"empty values": empty,
		"no .p12": {"MISE_TASK_NAME": secretsTask, ikewardinstall.P12Var: " ", ikewardinstall.DNSVar: "10.20.0.53",
			ikewardinstall.DomainsVar: "example.internal", ikewardinstall.FloorsVar: "10.20.0.0/16"},
	} {
		m := ikewardMachine()
		m.Files[hostVars] = []byte("---\n")
		was := string(m.Files[values.VPNFile])
		if status, _, stderr := runIkeward(m, env, "values", "--plan"); status != 2 || !strings.Contains(stderr, values.VPNFile) {
			t.Errorf("%s: plan: status %d, stderr %q; want 2 and the file", name, status, stderr)
		}
		if string(m.Files[values.VPNFile]) != was {
			t.Errorf("%s: the plan changed the file", name)
		}
		if status, _, stderr := runIkeward(m, map[string]string{ikewardinstall.P12Var: ""}, "values"); status != 0 || string(m.Files[values.VPNFile]) != was {
			t.Errorf("%s: outside the task: status %d, stderr %q; want the file kept", name, status, stderr)
		}
		if status, _, stderr := runIkeward(m, env, "values"); status != 0 || stderr == "" {
			t.Fatalf("%s: status %d, stderr %q; want the removal said", name, status, stderr)
		}
		if _, held := m.Files[values.VPNFile]; held {
			t.Errorf("%s: kept the file", name)
		}
	}
}

// WS_VPN false removes the file in the task's run, with the secrets' values whole.
func TestIkewardValuesRemovesTheFileWithTheVPNOff(t *testing.T) {
	t.Parallel()
	m := ikewardMachine()
	m.Files[hostVars] = []byte("WS_VPN: false\n")
	if status, _, stderr := runIkeward(m, vpnValues("10.20.0.53", "example.internal", "10.20.0.0/16"), "values"); status != 0 {
		t.Fatalf("status %d, stderr %q", status, stderr)
	}
	if _, held := m.Files[values.VPNFile]; held {
		t.Error("WS_VPN false kept the file")
	}
}

func TestIkewardValuesRefusesWithNoValue(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, dns, domains, floors, says string
	}{
		{"a resolver outside the floors", "10.30.0.53", "example.internal", "10.20.0.0/16", "WS_VPN_DNS lies in no range"},
		{"no resolver", "", "example.internal", "10.20.0.0/16", "the VPN needs WS_VPN_DNS"},
		{"no domain", "10.20.0.53", "", "10.20.0.0/16", "at least one domain in WS_VPN_DOMAINS"},
		{"no floor", "10.30.0.53", "example.internal", "", "at least one range in WS_VPN_FLOORS"},
		{"a floor over the tailnet", "10.20.0.53", "example.internal", "10.20.0.0/16 100.100.0.0/16", "overlaps the tailnet's range"},
		{"a floor over the slots", "10.20.0.53", "example.internal", "10.20.0.0/16 10.99.0.0/16", "overlaps the hosts' slots"},
		{"a floor that is no range", "10.20.0.53", "example.internal", "10.20.0.0/16 10.40.0.0", "WS_VPN_FLOORS holds a range that is no IPv4 range"},
		{"a domain of the wrong form", "10.20.0.53", "-bad-.example", "10.20.0.0/16", "WS_VPN_DOMAINS holds a name"},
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
