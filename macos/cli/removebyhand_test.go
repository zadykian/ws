package cli

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
)

// newFleetLine ends a line by hand where the removed host lab keeps the fleet key.
const newFleetLine = "Then give the fleet a new key, which lab keeps: see " +
	"macos/roles/secrets/README.md#a-new-fleet-key-by-hand\n"

func TestRemoveWithoutTheMacsFnoxKeyLeavesItByHand(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	m.Results[bootstrapLine] = effecttest.Result{}
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	want := "removed lab\nBy hand: this Mac has no fnox key, " + fnoxKeyFile + ": from a Mac that has one, delete " +
		"the deploy key titled lab from the secrets' repository, and each signing key titled GUEST@lab at https://github.com/settings/keys. " + newFleetLine + recordLine
	if status != 0 || stdout != want {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 0 and %q", status, stdout, stderr, want)
	}
	if cloned(m.Calls) {
		t.Errorf("remove without fnox's key cloned the secrets: %q", m.Calls)
	}
}

func TestRemoveBySkipSecretsLeavesTheKeyByHand(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _ := removeSecretsFixture(t, nil)
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab", "--skip-secrets")
	want := "removed lab\nBy hand: remove skipped the secrets: delete the deploy key titled lab " +
		"from the secrets' repository, and each signing key titled GUEST@lab at " +
		"https://github.com/settings/keys. " + newFleetLine + recordLine
	if status != 0 || stdout != want {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 0 and %q", status, stdout, stderr, want)
	}
	if cloned(mac.Calls) || callAt(mac.Calls, secrets.GH) >= 0 || len(mac.Fnoxed()) != 0 {
		t.Errorf("remove --skip-secrets touched the secrets: %q", mac.Calls)
	}
	if callAt(mac.Calls, "rm -rf /etc/ws/servers/lab") < 0 || callAt(mac.Calls, "ssh-keygen -R host.lab") < 0 {
		t.Errorf("remove --skip-secrets left lab on the Mac: %q", mac.Calls)
	}
}
