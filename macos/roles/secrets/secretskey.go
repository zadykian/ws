package secrets

import (
	"fmt"
	"strings"

	"github.com/zadykian/ws/internal/agekey"
)

// DeployPub is a host agent's deploy key, which the host's setup writes, 0644, with a TPM or
// without one.
const DeployPub = "/var/lib/ws/keys/host/deploy.pub"

// Key is what a host's setup leaves for add: its secrets key's recipient, which opens its guests'
// values, and its agent's deploy key, which fetches them.
type Key struct {
	Recipient, DeployKey string
}

// KeyOf reads a host's secrets-key.pub and deploy.pub from their texts. A deploy key keeps its type
// and base64 alone, as gh lists it.
func KeyOf(pub, deploy []byte) (Key, error) {
	r := strings.TrimSuffix(string(pub), "\n")
	if !agekey.Recipient.MatchString(r) {
		return Key{}, fmt.Errorf("%s holds no age recipient", agekey.SecretsKeyPub)
	}
	f := strings.Fields(string(deploy))
	if len(f) < 2 || !deployKeyForm.MatchString(f[0]+" "+f[1]) {
		return Key{}, fmt.Errorf("%s holds no key of the form ecdsa-sha2-nistp256 BASE64", DeployPub)
	}
	return Key{Recipient: r, DeployKey: f[0] + " " + f[1]}, nil
}
