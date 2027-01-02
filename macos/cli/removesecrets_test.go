package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

// The bootstrap that remove runs last, and the command that sends srv the fleet key: ssh may not
// prompt, nor take a key that known_hosts lacks.
const (
	bootstrapLine = "/usr/local/bin/mise -C /opt/ws/macos bootstrap --yes"
	srvSealLine   = "ssh -o BatchMode=yes -o StrictHostKeyChecking=yes -o ConnectTimeout=10 host.srv " +
		"/usr/local/bin/ws ubuntu host secrets-key fleet"
)

// removeSecretsFixture is removeFixture on a Mac that ran init, whose server srv takes the new fleet
// key. Its repository holds files, or fnox.toml alone where files is nil, and fleet.age, which opens
// to the returned identity. rm only records its calls, so a test can read the clone's files.
func removeSecretsFixture(t *testing.T, files map[string]string) (enginecli.Env, *secretstest.Mac, *age.X25519Identity) {
	t.Helper()
	if files == nil {
		files = map[string]string{secrets.SharedFile: sharedText}
	}
	p, fake := removeFixture()
	fake.Files[fnoxKeyFile] = []byte("AGE-PLUGIN-YUBIKEY-1QQQ\n")
	fake.Results[bootstrapLine] = effecttest.Result{}
	fake.Results[srvSealLine] = effecttest.Result{}
	fake.Results[signingList] = effecttest.Result{}
	fleet, _ := fleetSeam(t, files)
	mac := secretstest.New(fake, files)
	p.Machine = mac
	return p, mac, fleet
}

// The fleet's new key lands before the deploy key titled lab goes, and the host last. lab answers no
// ssh here, as a dead host does.
func TestRemoveChangesTheSecretsBeforeTheHost(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, nil)
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "lab", Key: labDeploy, ReadOnly: true},
		{ID: 6, Title: "lab2", Key: olderDeploy, ReadOnly: true}}
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 0 {
		t.Fatalf("remove lab: status = %d, stderr = %q", status, stderr)
	}
	at := -1
	for _, part := range []string{secrets.GH + " pr merge", secrets.GH + " api -X DELETE repos/o/n/keys/5", "run " + dropLine("host.lab"), "rm -rf /etc/ws/servers/lab"} {
		i := callAt(mac.Calls, part)
		if i <= at {
			t.Fatalf("%q comes at %d, after %d, in\n%q", part, i, at, mac.Calls)
		}
		at = i
	}
	if !strings.HasPrefix(stdout, "a card signs the commit on ws/remove-lab-") || !strings.Contains(stdout, "\nopened "+secretstest.Pull) ||
		!recordAlone(stdout) {
		t.Errorf("stdout = %q, want the card's signature, the pull request and the record alone by hand", stdout)
	}
	if callAt(mac.Calls, "repos/o/n/keys/6") >= 0 {
		t.Errorf("remove of lab deleted lab2's deploy key: %q", mac.Calls)
	}
	if callAt(mac.Calls, findLab) < callAt(mac.Calls, " -X DELETE ") {
		t.Errorf("remove of a host read its key in known_hosts before the secrets went: %q", mac.Calls)
	}
}

func TestRemoveKeepsTheServerWhereTheSecretsFail(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, nil)
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "lab", Key: labDeploy, ReadOnly: true}}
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

func TestRemoveOutOfReachOfTheSecretsSaysHowToGoOn(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, nil)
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

// srv, the server left, takes the new key and the old before the new one lands. So it opens main on
// either side of the landing.
func TestRemoveSendsTheHostsLeftTheNewKeyBesideTheOldBeforeItLands(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, old := removeSecretsFixture(t, nil)
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 0 || !recordAlone(stdout) {
		t.Fatalf("remove lab: status = %d, stdout = %q, stderr = %q", status, stdout, stderr)
	}
	landed := mac.Landed()
	if len(landed) != 1 || !slices.Equal(landed[0].Files, []string{secrets.SharedFile, secrets.FleetFile}) {
		t.Fatalf("remove landed %+v, want the fleet's new key by one pull request", landed)
	}
	seal := callAt(mac.Calls, srvSealLine)
	if seal < 0 || seal > callAt(mac.Calls, " pr create ") {
		t.Errorf("srv took the key at %d, after the fleet's pull request, in %q", seal, mac.Calls)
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
		t.Errorf("srv took %d lines, want the new key that fnox.toml names, then the old", len(lines))
	}
	if sealed := string(mac.Machine.Files[mac.Dir+"/"+secrets.FleetFile]); sealed != "sealed to age1tag1qnano age1qbackup\n" {
		t.Errorf("fleet.age = %q, want it sealed to the Nano and the backup", sealed)
	}
	for _, text := range []string{stdout, stderr, strings.Join(mac.Calls, "\n")} {
		if strings.Contains(text, "AGE-SECRET-KEY-1") {
			t.Errorf("an identity shows in %q", text)
		}
	}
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
	p, mac, _ := removeSecretsFixture(t, nil)
	mac.Results[srvSealLine] = effecttest.Result{Err: effecttest.ExitError(255)}
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	want := "By hand: srv took no new fleet key, and opens no shared value once it lands: run ws macos servers enroll srv\n" + recordLine
	if status != 0 || !strings.HasSuffix(stdout, want) || len(mac.Landed()) != 1 {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 0, the change landed and %q", status, stdout, stderr, want)
	}
}

func TestRemoveBySkipSecretsRotatesNothing(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, nil)
	status, _, stderr := runWs(p, "macos", "servers", "remove", "lab", "--skip-secrets")
	if status != 0 || callAt(mac.Calls, srvSealLine) >= 0 || len(mac.Landed()) != 0 || cloned(mac.Calls) {
		t.Errorf("status = %d, stderr = %q, calls %q; want no key sent and nothing landed", status, stderr, mac.Calls)
	}
}

// A new key that cannot be made keeps lab, and its way out names the fleet's new key.
func TestRemoveRefusesSecretsWithNoFleet(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, map[string]string{secrets.SharedFile: noFleetText})
	status, _, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 1 || !strings.Contains(stderr, "fnox.toml has no recipient fleet: run ws macos secrets init first") ||
		!strings.Contains(stderr, "or run remove --skip-secrets and do by hand what it prints, a new fleet key included") ||
		callAt(mac.Calls, srvSealLine) >= 0 {
		t.Errorf("status = %d, stderr = %q; want the missing fleet named and no key sent", status, stderr)
	}
}

// fnox prints a plain value, as where it passes and where it fails, and ws passes none of it on.
func TestRemoveKeepsTheValuesOutOfItsOutput(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for _, fail := range []error{nil, errors.New("exit status 1")} {
		p, mac, _ := removeSecretsFixture(t, nil)
		mac.FnoxErr = fail
		status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
		if (status != 0) != (fail != nil) || len(mac.Fnoxed()) == 0 {
			t.Fatalf("fnox failing with %v: status = %d, stderr = %q", fail, status, stderr)
		}
		for where, text := range map[string]string{"stdout": stdout, "stderr": stderr,
			"the calls": strings.Join(mac.Calls, "\n"), "the inputs": strings.Join(mac.Inputs, "\n")} {
			if strings.Contains(text, secretstest.Plain) || strings.Contains(text, "c2VhbGVk") {
				t.Errorf("fnox failing with %v: %s hold a value: %q", fail, where, text)
			}
		}
	}
}

// The scopes that gh's login holds, as auth status lists them.
const scopesLine = secrets.GH + " auth status --hostname github.com --active --json hosts"

func scopes(list string) effecttest.Result {
	return effecttest.Result{Out: []byte(`{"hosts":{"github.com":[{"state":"success","scopes":"` + list + `"}]}}`)}
}

// The keys titled GUEST@lab go, and those of another server stay, as do those whose title before
// @lab is no guest's name.
func TestRemoveDeletesTheSigningKeysOfTheServer(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, nil)
	mac.Results[signingList] = effecttest.Result{Out: []byte("3\tmain@lab\t" + mainSign + "\n4\tmain@srv\t" + devSign +
		"\n5\tlab\t" + devSign + "\n6\tMy Mac@lab\t" + devSign + "\n7\tme.work@lab\t" + devSign + "\n")}
	mac.Results[scopesLine] = scopes("repo, admin:ssh_signing_key")
	mac.Results[deleteSign] = effecttest.Result{}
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
	for _, held := range []effecttest.Result{scopes("repo, write:ssh_signing_key"), scopes("")} {
		p, mac, _ := removeSecretsFixture(t, nil)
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
	p, mac, _ := removeSecretsFixture(t, nil)
	mac.Results[signingList] = effecttest.Result{Err: effecttest.ExitError(1)}
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	want := "By hand: delete each signing key titled GUEST@lab at https://github.com/settings/keys\n"
	if status != 0 || !strings.Contains(stdout, want) || !strings.Contains(stdout, "gh auth refresh -s") {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want %q", status, stdout, stderr, want)
	}
}
