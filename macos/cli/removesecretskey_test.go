package cli

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
)

// A host that is down, or answers with no profile's name, leaves its label to the user. The fleet
// takes a new key all the same, as the host may keep the old one.
func TestRemoveOfAHostThatGivesNoHostnameLeavesTheSecretsByHand(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for _, res := range []effecttest.Result{
		{Err: exec.Command("sh", "-c", "exit 255").Run()},
		{Out: []byte("backup\n")},
		{Out: []byte("a.b\n")},
	} {
		p, mac, _ := removeSecretsFixture(t, heldBy(labRecipient))
		mac.Results[removeHostnameLine] = res
		status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
		want := "removed lab\nBy hand: ssh gave no hostname of lab: where add ran for it, drop the secrets key and deploy key of its hostname from the secrets' " +
			"recipients and deploy keys\n" + recordLine
		if status != 0 || !strings.HasSuffix(stdout, want) {
			t.Errorf("%+v: status = %d, stdout = %q, stderr = %q; want 0 and %q", res, status, stdout, stderr, want)
		}
		if landed := mac.Landed(); len(landed) != 1 || landed[0].Topic != "remove-lab" ||
			!slices.Equal(landed[0].Files, []string{secrets.SharedFile, secrets.FleetFile}) {
			t.Errorf("%+v: remove of a host that gave no hostname landed %+v, want the new fleet key alone", res, landed)
		}
	}
}

// A host that rebuilt its secrets key since add still has its label and deploy key dropped, by
// hostname.
func TestRemoveOfAHostDropsItsLabelWhateverSecretsKeyItHolds(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, heldBy(olderRecipient))
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: labDeploy, ReadOnly: true}}
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 0 || !recordAlone(stdout) || callAt(mac.Calls, " api -X DELETE repos/o/n/keys/5") < 0 {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want the deploy key deleted and the record alone by hand", status, stdout, stderr)
	}
	if landed := mac.Landed(); len(landed) != 1 || strings.Contains(mac.Files()["fnox.ws-a.toml"], "ws-a = ") {
		t.Errorf("remove landed %+v and left %q, want the label ws-a out", landed, mac.Files())
	}
}
