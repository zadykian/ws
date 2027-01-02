package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/values"
)

// The Mac's last server goes as any other, a refused file's too. servers check then fails as before
// the first server.
func TestRemoveTakesTheLastServer(t *testing.T) {
	t.Parallel()
	for name, file := range map[string]string{"a good file": slotted("1"), "a refused file": values.Text("WS_SLOT", "99")} {
		p, m := removeFixture()
		labAlone(file)(m)
		m.Results[bootstrapLine] = effecttest.Result{}
		status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
		if status != 0 || !strings.HasPrefix(stdout, "removed lab\n") || !strings.HasSuffix(stdout, recordLine) ||
			!slices.Contains(m.Calls, "run "+bootstrapLine) {
			t.Errorf("%s: status = %d, stdout = %q, stderr = %q, calls %q; want 0, lab removed and the bootstrap run",
				name, status, stdout, stderr, m.Calls)
		}
		want := "no server in /etc/ws/servers: add one by ws macos servers add NAME"
		if status, _, stderr := runWs(p, "macos", "servers", "check"); status != 1 || !strings.Contains(stderr, want) {
			t.Errorf("%s: servers check after it: status = %d, stderr = %q; want 1 and %q", name, status, stderr, want)
		}
	}
}

// The last server's host keeps the fleet key too, so a new one lands though no server takes it, and
// its deploy key goes.
func TestRemoveOfTheLastServerChangesTheSecrets(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, nil)
	labAlone(slotted("1"))(mac.Machine)
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "lab", Key: labDeploy, ReadOnly: true}}
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	landed := mac.Landed()
	if status != 0 || !recordAlone(stdout) || len(landed) != 1 ||
		!slices.Equal(landed[0].Files, []string{secrets.SharedFile, secrets.FleetFile}) ||
		callAt(mac.Calls, secrets.GH+" api -X DELETE repos/o/n/keys/5") < 0 {
		t.Errorf("status = %d, stdout = %q, stderr = %q, landed %+v, calls %q; want 0, the fleet's new key landed and "+
			"the deploy key deleted", status, stdout, stderr, landed, mac.Calls)
	}
	if callAt(mac.Calls, "secrets-key fleet") >= 0 {
		t.Errorf("a host was sent the fleet's key: %q", mac.Calls)
	}
}
