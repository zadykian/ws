package secrets

import (
	"fmt"
	"strings"

	"github.com/zadykian/ws/internal/agekey"
)

// DeployPub is a host agent's deploy key, which the host's setup writes, 0644, with a TPM or
// without one.
const DeployPub = "/var/lib/ws/keys/host/deploy.pub"

// Key is what a host's setup leaves: its secrets key's recipient, which opens its profile's values,
// and its agent's deploy key, which fetches them.
type Key struct {
	Recipient, DeployKey string
}

// RecipientOf reads a host's secrets-key.pub from its text.
func RecipientOf(pub []byte) (string, error) {
	r := strings.TrimSuffix(string(pub), "\n")
	if !agekey.Recipient.MatchString(r) {
		return "", fmt.Errorf("%s holds no age recipient", agekey.SecretsKeyPub)
	}
	return r, nil
}

// DeployKeyOf reads a host's deploy.pub from its text. A deploy key keeps its type and base64 alone,
// as gh lists it.
func DeployKeyOf(deploy []byte) (string, error) {
	f := strings.Fields(string(deploy))
	if len(f) < 2 || !deployKeyForm.MatchString(f[0]+" "+f[1]) {
		return "", fmt.Errorf("%s holds no key of the form ecdsa-sha2-nistp256 BASE64", DeployPub)
	}
	return f[0] + " " + f[1], nil
}
