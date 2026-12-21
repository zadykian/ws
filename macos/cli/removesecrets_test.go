package cli

import (
	"errors"
	"strings"
	"testing"

	"filippo.io/age"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

// The bootstrap that remove runs last, and the question that it asks a host: ssh may not prompt.
const (
	bootstrapLine      = "mise -C /opt/ws/macos bootstrap --yes"
	removeHostnameLine = "ssh -o BatchMode=yes -o ConnectTimeout=10 host.lab hostname"
	wsSealLine         = "ssh -o BatchMode=yes -o StrictHostKeyChecking=yes -o ConnectTimeout=10 host.ws " +
		"/usr/local/bin/ws ubuntu host secrets-key fleet"
)

// removeSecretsFixture is removeFixture on a Mac that ran init. Its secrets repository holds files
// and fleet.age, which opens to the returned identity, and its server ws takes the new fleet key. rm
// only records its calls, so the clone's files stay for the test to read.
func removeSecretsFixture(t *testing.T, files map[string]string) (enginecli.Env, *secretstest.Mac, *age.X25519Identity) {
	t.Helper()
	p, fake := removeFixture()
	fake.Files[fnoxKeyFile] = []byte("AGE-PLUGIN-YUBIKEY-1QQQ\n")
	fake.Results[bootstrapLine] = effecttest.Result{}
	fake.Results[wsSealLine] = effecttest.Result{}
	fake.Results[signingList] = effecttest.Result{}
	fleet, _ := fleetSeam(t, files)
	mac := secretstest.New(fake, files)
	p.Machine = mac
	return p, mac, fleet
}

// A host's secrets key leaves the tables, and its agent's deploy key goes by the secrets key's label.
func TestRemoveDropsTheSecretsKeyFromTheSecretsBeforeTheHost(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, heldBy(labRecipient))
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: labDeploy, ReadOnly: true}}
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 0 {
		t.Fatalf("remove lab: status = %d, stderr = %q", status, stderr)
	}
	at := -1
	for _, part := range []string{removeHostnameLine, secrets.GH + " pr merge", secrets.GH + " api -X DELETE repos/o/n/keys/5",
		"run ssh-keygen -R host.lab", "rm -rf /etc/ws/servers/lab"} {
		i := callAt(mac.Calls, part)
		if i <= at {
			t.Fatalf("%q comes at %d, after %d, in\n%q", part, i, at, mac.Calls)
		}
		at = i
	}
	if !strings.HasPrefix(stdout, "opened "+secretstest.Pull) || !recordAlone(stdout) {
		t.Errorf("stdout = %q, want the pull request first and the record alone by hand", stdout)
	}
	if callAt(mac.Calls, findLab) >= 0 {
		t.Errorf("remove of a host read its key in known_hosts: %q", mac.Calls)
	}
}

func TestRemoveKeepsTheServerWhereTheSecretsFail(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, heldBy(labRecipient))
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: labDeploy, ReadOnly: true}}
	mac.Results[secrets.GH+" pr checks "+secretstest.Pull+" --json name,bucket"] = effecttest.Result{
		Out: []byte(`[{"name":"values","bucket":"fail"},{"name":"gitleaks","bucket":"pass"}]`)}
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 1 || !strings.Contains(stderr, secretstest.Pull) || !strings.Contains(stderr, "lab stays on the Mac") {
		t.Errorf("a failed landing: status = %d, stderr = %q; want 1, the link and the server kept", status, stderr)
	}
	if strings.Contains(stdout, "removed") {
		t.Errorf("stdout = %q; want no removal", stdout)
	}
	for _, part := range []string{"ssh-keygen -R host.lab", "rm -rf /etc/ws/servers/lab", " -X DELETE "} {
		if callAt(mac.Calls, part) >= 0 {
			t.Errorf("a failed landing ran %q", part)
		}
	}
	if _, ok := mac.Machine.Files["/etc/ws/servers/lab/values.yml"]; !ok {
		t.Error("the server's file is gone")
	}
}

func TestRemoveWithoutTheMacsFnoxKeyLeavesItByHand(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	m.Results[bootstrapLine] = effecttest.Result{}
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	want := "removed lab\nBy hand: this Mac has no fnox key, " + fnoxKeyFile + ": from a Mac that has one, drop " +
		"the secrets key and deploy key of lab's hostname from the secrets' recipients and deploy keys, and each " +
		"signing key titled GUEST@lab at https://github.com/settings/keys. " + newFleetLine + recordLine
	if status != 0 || stdout != want {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 0 and %q", status, stdout, stderr, want)
	}
	if cloned(m.Calls) || callAt(m.Calls, removeHostnameLine) >= 0 {
		t.Errorf("remove without fnox's key cloned the secrets or asked the host: %q", m.Calls)
	}
}

func TestRemoveOutOfReachOfTheSecretsSaysHowToGoOn(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, heldBy(labRecipient))
	mac.Results[secrets.GH+" api repos/o/n --jq .private"] = effecttest.Result{Err: errors.New("exit status 1")}
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	for _, part := range []string{"mend it, or run remove --skip-secrets and do by hand what it prints, a new fleet " +
		"key included", "lab stays on the Mac: run remove again"} {
		if status != 1 || !strings.Contains(stderr, part) {
			t.Errorf("remove offline: status = %d, stderr = %q; want 1 and %q", status, stderr, part)
		}
	}
	if strings.Contains(stdout, "removed") || callAt(mac.Calls, "ssh-keygen -R host.lab") >= 0 {
		t.Errorf("remove offline went on: stdout = %q, calls %q", stdout, mac.Calls)
	}
}

func TestRemoveBySkipSecretsLeavesTheKeyByHand(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, heldBy(labRecipient))
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab", "--skip-secrets")
	want := "removed lab\nBy hand: remove skipped the secrets: drop the secrets key and deploy key of lab's " +
		"hostname from the secrets' recipients and deploy keys, and each signing key titled GUEST@lab at " +
		"https://github.com/settings/keys. " + newFleetLine + recordLine
	if status != 0 || stdout != want {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 0 and %q", status, stdout, stderr, want)
	}
	if cloned(mac.Calls) || callAt(mac.Calls, secrets.GH) >= 0 || len(mac.Fnoxed()) != 0 ||
		callAt(mac.Calls, removeHostnameLine) >= 0 {
		t.Errorf("remove --skip-secrets touched the secrets or asked the host: %q", mac.Calls)
	}
	if callAt(mac.Calls, "rm -rf /etc/ws/servers/lab") < 0 || callAt(mac.Calls, "ssh-keygen -R host.lab") < 0 {
		t.Errorf("remove --skip-secrets left lab on the Mac: %q", mac.Calls)
	}
}

// ws, the server left, takes the new key and the old before the new one lands. So it opens main on
// either side of the landing.
func TestRemoveSendsTheHostsLeftTheNewKeyBesideTheOldBeforeItLands(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, old := removeSecretsFixture(t, heldBy(labRecipient))
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 0 || !recordAlone(stdout) {
		t.Fatalf("remove lab: status = %d, stdout = %q, stderr = %q", status, stdout, stderr)
	}
	landed := mac.Landed()
	if len(landed) != 2 || landed[1].Topic != "fleet" || landed[1].Body != "After the removal of lab." {
		t.Fatalf("remove landed %+v, want the secrets key out, then the fleet's new key", landed)
	}
	seal := callAt(mac.Calls, wsSealLine)
	if seal < 0 || seal > lastAt(mac.Calls, " pr create ") {
		t.Errorf("ws took the key at %d, after the fleet's pull request, in %q", seal, mac.Calls)
	}
	var sent string
	for _, in := range mac.Inputs {
		if strings.HasSuffix(in, old.String()+"\n") {
			sent = in
		}
	}
	lines := strings.Split(strings.TrimSuffix(sent, "\n"), "\n")
	if len(lines) != 2 || lines[1] != old.String() || lines[0] == old.String() ||
		!strings.Contains(mac.Files()[secrets.SharedFile], fleetRecipientOf(t, lines[0])) {
		t.Errorf("ws took %d lines, want the new key that fnox.toml names, then the old", len(lines))
	}
	if sealed := string(mac.Machine.Files[mac.Dir+"/"+secrets.FleetFile]); sealed != "sealed to age1yubikey1qnano age1qbackup\n" {
		t.Errorf("fleet.age = %q, want it sealed to the Nano and the backup", sealed)
	}
	for _, text := range []string{stdout, stderr, strings.Join(mac.Calls, "\n")} {
		if strings.Contains(text, "AGE-SECRET-KEY-1") {
			t.Errorf("an identity shows in %q", text)
		}
	}
}

// lastAt is the index of the last call that holds part, or -1.
func lastAt(calls []string, part string) int {
	for i := len(calls) - 1; i >= 0; i-- {
		if strings.Contains(calls[i], part) {
			return i
		}
	}
	return -1
}

func fleetRecipientOf(t *testing.T, identity string) string {
	t.Helper()
	id, err := age.ParseX25519Identity(identity)
	if err != nil {
		t.Fatal("the line sent is no identity")
	}
	return id.Recipient().String()
}

// A server out of reach gets the key by enroll later: remove goes on, and says so.
func TestRemoveNamesEnrollForAHostOutOfReach(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, heldBy(labRecipient))
	mac.Results[wsSealLine] = effecttest.Result{Err: effecttest.ExitError(255)}
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	want := "By hand: ws took no new fleet key, and opens no shared value once it lands: run ws macos servers enroll --server ws\n" + recordLine
	if status != 0 || !strings.HasSuffix(stdout, want) || len(mac.Landed()) != 2 {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 0, both landed and %q", status, stdout, stderr, want)
	}
}

func TestRemoveRefusesWhileAnEarlierFleetKeyWaits(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, heldBy(labRecipient))
	mac.Results[secretstest.PullsLine] = effecttest.Result{Out: []byte("ws/fleet-20261212-101010\thttps://github.com/o/n/pull/9\n")}
	status, _, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 1 || !strings.Contains(stderr, "a change of the secrets waits in https://github.com/o/n/pull/9: merge it "+
		"once its checks pass, or close it: mend it, or run remove --skip-secrets") || !strings.Contains(stderr, "lab stays on the Mac") {
		t.Errorf("status = %d, stderr = %q; want the waiting key named and lab kept", status, stderr)
	}
	if callAt(mac.Calls, wsSealLine) >= 0 || callAt(mac.Calls, "rm -rf /etc/ws/servers/lab") >= 0 {
		t.Errorf("remove sent a key or removed lab: %q", mac.Calls)
	}
}

func TestRemoveBySkipSecretsRotatesNothing(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, heldBy(labRecipient))
	status, _, stderr := runWs(p, "macos", "servers", "remove", "lab", "--skip-secrets")
	if status != 0 || callAt(mac.Calls, wsSealLine) >= 0 || len(mac.Landed()) != 0 || cloned(mac.Calls) {
		t.Errorf("status = %d, stderr = %q, calls %q; want no key sent and nothing landed", status, stderr, mac.Calls)
	}
}

// newFleetLine ends a line by hand where the removed host lab keeps the fleet key.
const newFleetLine = "Then give the fleet a new key, which lab keeps: see " +
	"macos/roles/secrets/README.md#a-new-fleet-key-by-hand\n"

// A rotation that fails keeps lab, and its way out names the fleet's new key.
func TestRemoveRefusesSecretsWithNoFleet(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	files := heldBy(labRecipient)
	files[secrets.SharedFile] = noFleetText
	p, mac, _ := removeSecretsFixture(t, files)
	status, _, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 1 || !strings.Contains(stderr, "fnox.toml has no recipient fleet: run ws macos secrets init first") ||
		!strings.Contains(stderr, "or run remove --skip-secrets and do by hand what it prints, a new fleet key included") ||
		callAt(mac.Calls, wsSealLine) >= 0 {
		t.Errorf("status = %d, stderr = %q; want the missing fleet named and no key sent", status, stderr)
	}
}

// The scopes that gh's login holds, by the header of GitHub's answer.
const scopesLine = secrets.GH + " api --include user"

func scopes(list string) effecttest.Result {
	return effecttest.Result{Out: []byte("HTTP/2.0 200 OK\nX-Oauth-Scopes: " + list + "\n\n{}")}
}

// The keys titled GUEST@lab go, and those of another server stay, as do those whose title before
// @lab is no guest's name.
func TestRemoveDeletesTheSigningKeysOfTheServer(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, heldBy(labRecipient))
	mac.Results[signingList] = effecttest.Result{Out: []byte("3\tmain@lab\t" + mainSign + "\n4\tmain@ws\t" + devSign +
		"\n5\tlab\t" + devSign + "\n6\tMy Mac@lab\t" + devSign + "\n7\tme.work@lab\t" + devSign + "\n")}
	mac.Results[scopesLine] = scopes("repo, admin:ssh_signing_key")
	mac.Results[secrets.GH+" api -X DELETE user/ssh_signing_keys/3"] = effecttest.Result{}
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 0 || !strings.Contains(stdout, "deleted the signing key main@lab\n") || !recordAlone(stdout) {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want main@lab deleted", status, stdout, stderr)
	}
	for _, id := range []string{"4", "5", "6", "7"} {
		if callAt(mac.Calls, "user/ssh_signing_keys/"+id) >= 0 {
			t.Errorf("remove deleted the key %s: %q", id, mac.Calls)
		}
	}
}

// Without the scope that deletes a key, each goes by hand, and the removal goes on.
func TestDropSigningKeysWithoutTheScopeNamesEachByHand(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for _, held := range []effecttest.Result{scopes("repo, write:ssh_signing_key"), {Out: []byte("HTTP/2.0 200 OK\n\n{}")}} {
		p, mac, _ := removeSecretsFixture(t, heldBy(labRecipient))
		mac.Results[signingList] = effecttest.Result{Out: []byte("3\tmain@lab\t" + mainSign + "\n")}
		mac.Results[scopesLine] = held
		status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
		want := "By hand: delete the signing key main@lab at https://github.com/settings/keys\n"
		if status != 0 || !strings.Contains(stdout, want) || !strings.Contains(stdout, "gh's login lacks admin:ssh_signing_key") ||
			callAt(mac.Calls, " -X DELETE user/") >= 0 {
			t.Errorf("status = %d, stdout = %q, stderr = %q; want %q", status, stdout, stderr, want)
		}
	}
}

// A list that gh refuses names the keys by their title's form.
func TestDropSigningKeysOfAListThatFailsGoByHand(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, heldBy(labRecipient))
	mac.Results[signingList] = effecttest.Result{Err: effecttest.ExitError(1)}
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	want := "By hand: delete each signing key titled GUEST@lab at https://github.com/settings/keys\n"
	if status != 0 || !strings.Contains(stdout, want) || !strings.Contains(stdout, "gh auth refresh -s") {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want %q", status, stdout, stderr, want)
	}
}
