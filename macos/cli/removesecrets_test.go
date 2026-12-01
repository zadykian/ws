package cli

import (
	"errors"
	"os/exec"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

// The bootstrap that remove runs last, and the question that it asks a host: ssh may not prompt.
const (
	bootstrapLine      = "mise -C /opt/ws/macos bootstrap --yes"
	removeHostnameLine = "ssh -o BatchMode=yes -o ConnectTimeout=10 lab hostname"
)

// removeSecretsFixture is removeFixture on a Mac that ran init, whose secrets repository holds
// files. rm only records its calls, so the clone's files stay for the test to read.
func removeSecretsFixture(files map[string]string) (enginecli.Env, *secretstest.Mac) {
	p, fake := removeFixture()
	fake.Files[fnoxKeyFile] = []byte("AGE-PLUGIN-YUBIKEY-1QQQ\n")
	fake.Results[bootstrapLine] = effecttest.Result{}
	mac := secretstest.New(fake, files)
	p.Machine = mac
	return p, mac
}

// A host's secrets key leaves the tables, and its agent's deploy key goes by the secrets key's label.
func TestRemoveDropsTheSecretsKeyFromTheSecretsBeforeTheHost(t *testing.T) {
	p, mac := removeSecretsFixture(heldBy(labRecipient))
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: labDeploy, ReadOnly: true}}
	status, stdout, stderr := runWs(p, "macos", "remove", "lab")
	if status != 0 {
		t.Fatalf("remove lab: status = %d, stderr = %q", status, stderr)
	}
	at := -1
	for _, part := range []string{removeHostnameLine, secrets.GH + " pr merge", secrets.GH + " api -X DELETE repos/o/n/keys/5",
		"run ssh-keygen -R lab", "rm -rf /etc/ws/servers/lab"} {
		i := callAt(mac.Calls, part)
		if i <= at {
			t.Fatalf("%q comes at %d, after %d, in\n%q", part, i, at, mac.Calls)
		}
		at = i
	}
	if !strings.HasPrefix(stdout, "opened "+secretstest.Pull) || strings.Contains(stdout, "By hand") {
		t.Errorf("stdout = %q, want the pull request first and nothing by hand", stdout)
	}
	if callAt(mac.Calls, findLab) >= 0 {
		t.Errorf("remove of a host read its key in known_hosts: %q", mac.Calls)
	}
}

func TestRemoveKeepsTheServerWhereTheSecretsFail(t *testing.T) {
	p, mac := removeSecretsFixture(heldBy(labRecipient))
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: labDeploy, ReadOnly: true}}
	mac.Results[secrets.GH+" pr checks "+secretstest.Pull+" --json name,bucket"] = effecttest.Result{
		Out: []byte(`[{"name":"values","bucket":"fail"},{"name":"gitleaks","bucket":"pass"}]`)}
	status, stdout, stderr := runWs(p, "macos", "remove", "lab")
	if status != 1 || !strings.Contains(stderr, secretstest.Pull) || !strings.Contains(stderr, "lab stays on the Mac") {
		t.Errorf("a failed landing: status = %d, stderr = %q; want 1, the link and the server kept", status, stderr)
	}
	if strings.Contains(stdout, "removed") {
		t.Errorf("stdout = %q; want no removal", stdout)
	}
	for _, part := range []string{"ssh-keygen -R lab", "rm -rf /etc/ws/servers/lab", " -X DELETE "} {
		if callAt(mac.Calls, part) >= 0 {
			t.Errorf("a failed landing ran %q", part)
		}
	}
	if _, ok := mac.Machine.Files["/etc/ws/servers/lab/values.yml"]; !ok {
		t.Error("the server's file is gone")
	}
}

func TestRemoveWithoutTheMacsFnoxKeyLeavesItByHand(t *testing.T) {
	p, m := removeFixture()
	m.Results[bootstrapLine] = effecttest.Result{}
	status, stdout, stderr := runWs(p, "macos", "remove", "lab")
	want := "removed lab\nBy hand: this Mac has no fnox key, " + fnoxKeyFile + ": from a Mac that has one, drop " +
		"the secrets key and deploy key of lab's hostname from the secrets' recipients and deploy keys\n"
	if status != 0 || stdout != want {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 0 and %q", status, stdout, stderr, want)
	}
	if cloned(m.Calls) || callAt(m.Calls, removeHostnameLine) >= 0 {
		t.Errorf("remove without fnox's key cloned the secrets or asked the host: %q", m.Calls)
	}
}

func TestRemoveOfAGuestWithNoKeyInKnownHostsLeavesTheSecretsByHand(t *testing.T) {
	p, mac := removeSecretsFixture(heldBy(labKey))
	asGuest(mac)
	mac.Results[findLab] = effecttest.Result{Err: exec.Command("sh", "-c", "exit 1").Run()}
	status, stdout, stderr := runWs(p, "macos", "remove", "lab")
	want := "removed lab\nBy hand: known_hosts holds no host key of lab: where add ran for it, drop its " +
		"hostname's recipients and deploy key from the secrets\n"
	if status != 0 || stdout != want {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 0 and %q", status, stdout, stderr, want)
	}
	if cloned(mac.Calls) || callAt(mac.Calls, secrets.GH) >= 0 {
		t.Errorf("remove of a server with no key in known_hosts touched the secrets: %q", mac.Calls)
	}
}

func TestRemoveOutOfReachOfTheSecretsSaysHowToGoOn(t *testing.T) {
	p, mac := removeSecretsFixture(heldBy(labRecipient))
	mac.Results[secrets.GH+" api repos/o/n --jq .private"] = effecttest.Result{Err: errors.New("exit status 1")}
	status, stdout, stderr := runWs(p, "macos", "remove", "lab")
	for _, part := range []string{"by git, gh and the Nano", "--skip-secrets", "lab stays on the Mac: run remove again"} {
		if status != 1 || !strings.Contains(stderr, part) {
			t.Errorf("remove offline: status = %d, stderr = %q; want 1 and %q", status, stderr, part)
		}
	}
	if strings.Contains(stdout, "removed") || callAt(mac.Calls, "ssh-keygen -R lab") >= 0 {
		t.Errorf("remove offline went on: stdout = %q, calls %q", stdout, mac.Calls)
	}
}

func TestRemoveBySkipSecretsLeavesTheKeyByHand(t *testing.T) {
	p, mac := removeSecretsFixture(heldBy(labRecipient))
	status, stdout, stderr := runWs(p, "macos", "remove", "lab", "--skip-secrets")
	want := "removed lab\nBy hand: remove skipped the secrets: drop the secrets key and deploy key of lab's " +
		"hostname from the secrets' recipients and deploy keys\n"
	if status != 0 || stdout != want {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 0 and %q", status, stdout, stderr, want)
	}
	if cloned(mac.Calls) || callAt(mac.Calls, secrets.GH) >= 0 || len(mac.Fnoxed()) != 0 ||
		callAt(mac.Calls, removeHostnameLine) >= 0 {
		t.Errorf("remove --skip-secrets touched the secrets or asked the host: %q", mac.Calls)
	}
	if callAt(mac.Calls, "rm -rf /etc/ws/servers/lab") < 0 || callAt(mac.Calls, "ssh-keygen -R lab") < 0 {
		t.Errorf("remove --skip-secrets left lab on the Mac: %q", mac.Calls)
	}
}
