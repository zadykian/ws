package cli

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
)

// newFleetLine ends a line by hand where the removed host lab keeps the fleet key.
const newFleetLine = "Then give the fleet a new key, which lab keeps: see " +
	"macos/roles/secrets/README.md#a-new-fleet-key-by-hand\n"

// A host that is down, or answers with a hostname that ws refuses, leaves its deploy key to the user. The fleet
// takes a new key all the same, as the host may keep the old one.
func TestRemoveOfAHostThatGivesNoHostnameLeavesTheSecretsByHand(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for _, res := range []effecttest.Result{
		{Err: exec.Command("sh", "-c", "exit 255").Run()},
		{Out: []byte("backup\n")},
		{Out: []byte("a.b\n")},
	} {
		p, mac, _ := removeSecretsFixture(t, nil)
		mac.Results[removeHostnameLine] = res
		status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
		want := "removed lab\nBy hand: ssh gave no hostname of lab: where enroll ran for it, delete the deploy key of its " +
			"hostname from the secrets' repository\n" + recordLine
		if status != 0 || !strings.HasSuffix(stdout, want) {
			t.Errorf("%+v: status = %d, stdout = %q, stderr = %q; want 0 and %q", res, status, stdout, stderr, want)
		}
		if landed := mac.Landed(); len(landed) != 1 || landed[0].Topic != "remove-lab" ||
			!slices.Equal(landed[0].Files, []string{secrets.SharedFile, secrets.FleetFile}) {
			t.Errorf("%+v: remove of a host that gave no hostname landed %+v, want the new fleet key alone", res, landed)
		}
	}
}

func TestRemoveWithoutTheMacsFnoxKeyLeavesItByHand(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	m.Results[bootstrapLine] = effecttest.Result{}
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	want := "removed lab\nBy hand: this Mac has no fnox key, " + fnoxKeyFile + ": from a Mac that has one, delete " +
		"the deploy key of lab's hostname from the secrets' repository, and each signing key titled GUEST@lab at https://github.com/settings/keys. " + newFleetLine + recordLine
	if status != 0 || stdout != want {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 0 and %q", status, stdout, stderr, want)
	}
	if cloned(m.Calls) || callAt(m.Calls, removeHostnameLine) >= 0 {
		t.Errorf("remove without fnox's key cloned the secrets or asked the host: %q", m.Calls)
	}
}

func TestRemoveBySkipSecretsLeavesTheKeyByHand(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, nil)
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab", "--skip-secrets")
	want := "removed lab\nBy hand: remove skipped the secrets: delete the deploy key of lab's hostname " +
		"from the secrets' repository, and each signing key titled GUEST@lab at " +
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
