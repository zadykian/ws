package secrets_test

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/macos/roles/secrets"
)

func TestKeeperOfTakesTheHostsTwoFiles(t *testing.T) {
	k, err := secrets.KeeperOf([]byte(keeperKey+"\n"), []byte(deployKey+" deploy\n"))
	if want := (secrets.Keeper{Recipient: keeperKey, DeployKey: deployKey}); err != nil || k != want {
		t.Errorf("KeeperOf gives %+v, %v, want %+v", k, err, want)
	}
}

func TestKeeperOfRefusesAnotherForm(t *testing.T) {
	for _, tc := range []struct{ pub, deploy, want string }{
		{"", deployKey, "keeper.pub holds no age recipient"},
		{keeperKey + "\n\n", deployKey, "keeper.pub"},
		{hostKey, deployKey, "keeper.pub"},
		{keeperKey, hostKey + " root@ws", "deploy.pub holds no key"},
		{keeperKey, "ecdsa-sha2-nistp256", "deploy.pub"},
	} {
		if _, err := secrets.KeeperOf([]byte(tc.pub), []byte(tc.deploy)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("KeeperOf(%q, %q) gives %v, want %q", tc.pub, tc.deploy, err, tc.want)
		}
	}
}
