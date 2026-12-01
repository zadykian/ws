package secrets_test

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/macos/roles/secrets"
)

func TestKeyOfTakesTheHostsTwoFiles(t *testing.T) {
	k, err := secrets.KeyOf([]byte(hostRecipient+"\n"), []byte(deployKey+" deploy\n"))
	if want := (secrets.Key{Recipient: hostRecipient, DeployKey: deployKey}); err != nil || k != want {
		t.Errorf("KeyOf gives %+v, %v, want %+v", k, err, want)
	}
}

func TestKeyOfRefusesAnotherForm(t *testing.T) {
	for _, tc := range []struct{ pub, deploy, want string }{
		{"", deployKey, "secrets-key.pub holds no age recipient"},
		{hostRecipient + "\n\n", deployKey, "secrets-key.pub"},
		{hostKey, deployKey, "secrets-key.pub"},
		{hostRecipient, hostKey + " root@ws", "deploy.pub holds no key"},
		{hostRecipient, "ecdsa-sha2-nistp256", "deploy.pub"},
	} {
		if _, err := secrets.KeyOf([]byte(tc.pub), []byte(tc.deploy)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("KeyOf(%q, %q) gives %v, want %q", tc.pub, tc.deploy, err, tc.want)
		}
	}
}
