package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/tunnel"
	"github.com/zadykian/ws/macos/values"
)

// keysToRemove has lab's file hold ikeward's keys, with ikeward's profile installed and each of its
// commands passing.
func keysToRemove(m *effecttest.Machine) {
	m.Files["/etc/ws/servers/lab/values.yml"] = []byte(labKeys)
	withProfile(m)
	for _, line := range []string{ikewardKeep, ikewardOff} {
		m.Results[line] = effecttest.Result{}
	}
	m.Results[bootstrapLine] = effecttest.Result{}
}

func TestRemoveUninstallsIkewardBetweenTheSecretsAndTheHost(t *testing.T) {
	p, mac := removeSecretsFixture(heldBy(labKey))
	keysToRemove(mac.Machine)
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: labKey, ReadOnly: true}}
	if status, _, stderr := runWs(p, "macos", "remove", "lab"); status != 0 {
		t.Fatalf("remove lab: status = %d, stderr = %q", status, stderr)
	}
	at := -1
	for _, part := range []string{secrets.GH + " pr merge", " -X DELETE repos/o/n/keys/5", "root " + ikewardKeep,
		"root rm -f " + tunnel.YieldFile, "root " + ikewardUninstall, "run ssh-keygen -R lab", "rm -rf /etc/ws/servers/lab"} {
		i := callAt(mac.Calls, part)
		if i <= at {
			t.Fatalf("%q comes at %d, after %d, in\n%q", part, i, at, mac.Calls)
		}
		at = i
	}
}

func TestRemoveWithNoProfileInstalledCallsNoSudoForIkeward(t *testing.T) {
	p, m := removeFixture()
	keysToRemove(m)
	delete(m.Dirs, "/etc/ikeward")
	status, stdout, stderr := runWs(p, "macos", "remove", "lab")
	if status != 0 || !strings.Contains(stdout, "removed lab") {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want lab removed", status, stdout, stderr)
	}
	if i := callAt(m.Calls, "root /usr/local/sbin/ikeward"); i >= 0 {
		t.Errorf("remove ran %q with no profile installed", m.Calls[i])
	}
}

func TestRemoveKeepsTheServerWhereIkewardsUninstallFails(t *testing.T) {
	p, m := removeFixture()
	keysToRemove(m)
	m.Results[ikewardUninstall] = effecttest.Result{Err: exitError(1)}
	status, stdout, stderr := runWs(p, "macos", "remove", "lab")
	if status != 1 || !strings.Contains(stderr, "lab stays on the Mac") || !strings.Contains(stderr, "run ws macos remove lab again") {
		t.Errorf("status = %d, stderr = %q; want 1, lab kept and remove named again", status, stderr)
	}
	if strings.Contains(stdout, "removed") || callAt(m.Calls, "ssh-keygen -R lab") >= 0 {
		t.Errorf("stdout = %q, calls = %q; want no removal and lab's host kept", stdout, m.Calls)
	}
	if _, ok := m.Files["/etc/ws/servers/lab/values.yml"]; !ok {
		t.Error("the server's file is gone")
	}
}

func TestRemoveBySkipSecretsStillUninstallsIkeward(t *testing.T) {
	p, m := removeFixture()
	keysToRemove(m)
	if status, _, stderr := runWs(p, "macos", "remove", "--skip-secrets", "lab"); status != 0 ||
		callAt(m.Calls, "root "+ikewardUninstall) < 0 {
		t.Errorf("status = %d, stderr = %q, calls = %q; want ikeward's uninstall", status, stderr, m.Calls)
	}
}

func TestRemoveOfAServerWithoutTheKeysLeavesIkeward(t *testing.T) {
	p, m := removeFixture()
	withProfile(m)
	m.Results[bootstrapLine] = effecttest.Result{}
	if status, _, stderr := runWs(p, "macos", "remove", "lab"); status != 0 {
		t.Fatalf("remove lab: status = %d, stderr = %q", status, stderr)
	}
	if i := callAt(m.Calls, "ikeward"); i >= 0 {
		t.Errorf("remove of a server without the keys ran %q", m.Calls[i])
	}
}

func TestRemoveUninstallsIkewardWhereAnotherServerHoldsTheKeysToo(t *testing.T) {
	p, m := removeFixture()
	keysToRemove(m)
	m.Files["/etc/ws/servers/ws/values.yml"] = []byte(values.Text("WS_SLOT", "0", "WS_IKEWARD_DNS", "10.20.0.54",
		"WS_IKEWARD_DOMAINS", "corp.example", "WS_IKEWARD_FLOORS", "10.20.0.0/16"))
	if status, _, stderr := runWs(p, "macos", "remove", "lab"); status != 0 ||
		callAt(m.Calls, "root "+ikewardUninstall) < 0 {
		t.Errorf("status = %d, stderr = %q, calls = %q; want ikeward's uninstall of the clashing server", status, stderr, m.Calls)
	}
}
