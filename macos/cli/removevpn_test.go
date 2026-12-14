package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// vpnToRemove has lab's VPN profile stand, with its removal passing, whatever lab's file holds.
func vpnToRemove(m *effecttest.Machine) {
	m.Results["profiles list"] = effecttest.Result{Out: []byte(vpnShown)}
	m.Results[vpnRemove] = effecttest.Result{}
	m.After = map[string]map[string]effecttest.Result{
		vpnRemove: {"profiles list": {Out: []byte("There are no configuration profiles installed\n")}},
	}
	m.Results[bootstrapLine] = effecttest.Result{}
}

func TestRemoveTakesTheVPNProfileBeforeTheHost(t *testing.T) {
	p, m := removeFixture()
	vpnToRemove(m)
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 0 || !strings.Contains(stdout, "removed lab") {
		t.Fatalf("status = %d, stdout = %q, stderr = %q; want lab removed", status, stdout, stderr)
	}
	if at := callAt(m.Calls, "root "+vpnRemove); at < 0 || at > callAt(m.Calls, "ssh-keygen -R host.lab") {
		t.Errorf("calls %q; want lab's VPN profile removed by sudo before its host", m.Calls)
	}
}

func TestRemoveWithNoVPNProfileAsksNoSudoForIt(t *testing.T) {
	p, m := removeFixture()
	m.Results[bootstrapLine] = effecttest.Result{}
	if status, _, stderr := runWs(p, "macos", "servers", "remove", "lab"); status != 0 || callAt(m.Calls, "profiles remove") >= 0 {
		t.Errorf("status = %d, stderr = %q, calls = %q; want no removal of a profile", status, stderr, m.Calls)
	}
}

func TestRemoveKeepsTheServerWhereTheVPNProfileStays(t *testing.T) {
	p, m := removeFixture()
	vpnToRemove(m)
	m.Results[vpnRemove] = effecttest.Result{Err: exitError(1)}
	status, _, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 1 || !strings.Contains(stderr, "lab stays on the Mac") || !strings.Contains(stderr, "run ws macos servers remove lab again") {
		t.Errorf("status = %d, stderr = %q; want 1, lab kept and remove named again", status, stderr)
	}
	if _, ok := m.Files["/etc/ws/servers/lab/values.yml"]; !ok || callAt(m.Calls, "ssh-keygen -R host.lab") >= 0 {
		t.Errorf("calls %q; want lab's file and host kept", m.Calls)
	}
}
