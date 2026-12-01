package cli

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
	"github.com/zadykian/ws/macos/values"
)

// asGuest makes lab a guest of ws, whose known_hosts line holds lab's ssh host key.
func asGuest(mac *secretstest.Mac) {
	mac.Machine.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text("WS_HOST", "ws", "WS_SLOT", "1", "WS_TUNNEL_PORT", "51821"))
	mac.Machine.Files[knownHosts] = []byte("ws ssh-ed25519 AAAA\nlab " + labKey + "\n")
	mac.Results[findLab] = effecttest.Result{Out: []byte("lab " + labKey + "\n")}
}

// A host that is down, or answers with no profile's name, leaves its label to the user.
func TestRemoveOfAHostThatGivesNoHostnameLeavesTheSecretsByHand(t *testing.T) {
	for _, res := range []effecttest.Result{
		{Err: exec.Command("sh", "-c", "exit 255").Run()},
		{Out: []byte("backup\n")},
		{Out: []byte("a.b\n")},
	} {
		p, mac := removeSecretsFixture(heldBy(labRecipient))
		mac.Results[removeHostnameLine] = res
		status, stdout, stderr := runWs(p, "macos", "remove", "lab")
		want := "removed lab\nBy hand: ssh gave no hostname of lab, as it is down or known_hosts holds no key of " +
			"it: where add ran for it, drop the secrets key and deploy key of its hostname from the secrets' " +
			"recipients and deploy keys\n"
		if status != 0 || stdout != want {
			t.Errorf("%+v: status = %d, stdout = %q, stderr = %q; want 0 and %q", res, status, stdout, stderr, want)
		}
		if cloned(mac.Calls) || callAt(mac.Calls, secrets.GH) >= 0 {
			t.Errorf("%+v: remove of a host that gave no hostname touched the secrets: %q", res, mac.Calls)
		}
	}
}

// A host that rebuilt its secrets key since add still has its label and deploy key dropped, by hostname.
func TestRemoveOfAHostDropsItsLabelWhateverSecretsKeyItHolds(t *testing.T) {
	p, mac := removeSecretsFixture(heldBy(olderRecipient))
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: labDeploy, ReadOnly: true}}
	status, stdout, stderr := runWs(p, "macos", "remove", "lab")
	if status != 0 || strings.Contains(stdout, "By hand") || callAt(mac.Calls, " api -X DELETE repos/o/n/keys/5") < 0 {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want the deploy key deleted and nothing by hand", status, stdout, stderr)
	}
	if landed := mac.Landed(); len(landed) != 1 || landed[0].Title != "chore: remove the secrets key of ws-a" {
		t.Errorf("remove landed %+v, want the secrets key of ws-a out", landed)
	}
}

// A guest whose file clashes with a server that stays is still a guest: no
// hostname is asked of it, and its ssh host key goes, as for any guest.
func TestRemoveOfAGuestWhoseFileClashesDropsItsHostKey(t *testing.T) {
	p, mac := removeSecretsFixture(heldBy(labKey))
	asGuest(mac)
	mac.Machine.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text("WS_HOST", "ws", "WS_SLOT", "0",
		"WS_TUNNEL_PORT", "51821"))
	status, stdout, stderr := runWs(p, "macos", "remove", "lab")
	if status != 0 || strings.Contains(stdout, "By hand") {
		t.Fatalf("remove lab: status = %d, stdout = %q, stderr = %q", status, stdout, stderr)
	}
	if callAt(mac.Calls, removeHostnameLine) >= 0 || callAt(mac.Calls, findLab) < 0 {
		t.Errorf("remove of a clashing guest asked it for a hostname: %q", mac.Calls)
	}
}

// A guest's ssh key stays in the tables until its host keeps its secrets alone (#1774).
func TestRemoveOfAGuestDropsItsHostKey(t *testing.T) {
	p, mac := removeSecretsFixture(heldBy(labKey))
	asGuest(mac)
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: labKey, ReadOnly: true}}
	status, stdout, stderr := runWs(p, "macos", "remove", "lab")
	if status != 0 || strings.Contains(stdout, "By hand") {
		t.Fatalf("remove lab: status = %d, stdout = %q, stderr = %q", status, stdout, stderr)
	}
	if callAt(mac.Calls, removeHostnameLine) >= 0 || callAt(mac.Calls, findLab) < 0 ||
		callAt(mac.Calls, secrets.GH+" api -X DELETE repos/o/n/keys/5") < 0 {
		t.Errorf("remove of a guest must drop its host key from known_hosts' line: %q", mac.Calls)
	}
	if landed := mac.Landed(); len(landed) != 1 || landed[0].Title != "chore: remove the host key of ws-a" {
		t.Errorf("remove landed %+v, want the host key of ws-a out", landed)
	}
}
