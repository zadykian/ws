package secrets_test

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/macos/roles/secrets"
)

func TestTheHostsTwoFilesRead(t *testing.T) {
	t.Parallel()
	r, err := secrets.RecipientOf([]byte(hostRecipient + "\n"))
	if err != nil || r != hostRecipient {
		t.Errorf("RecipientOf gives %q, %v, want %q", r, err, hostRecipient)
	}
	d, err := secrets.DeployKeyOf([]byte(deployKey + " deploy\n"))
	if err != nil || d != deployKey {
		t.Errorf("DeployKeyOf gives %q, %v, want %q", d, err, deployKey)
	}
}

func TestTheHostsFilesOfAnotherFormAreRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ pub, want string }{
		{"", "secrets-key.pub holds no age recipient"},
		{hostRecipient + "\n\n", "secrets-key.pub"},
		{hostKey, "secrets-key.pub"},
	} {
		if _, err := secrets.RecipientOf([]byte(tc.pub)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("RecipientOf(%q) gives %v, want %q", tc.pub, err, tc.want)
		}
	}
	for _, deploy := range []string{hostKey + " root@ws", "ecdsa-sha2-nistp256"} {
		if _, err := secrets.DeployKeyOf([]byte(deploy)); err == nil || !strings.Contains(err.Error(), "deploy.pub holds no key") {
			t.Errorf("DeployKeyOf(%q) gives %v, want a refusal", deploy, err)
		}
	}
}
