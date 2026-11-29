package secrets

import (
	"fmt"
	"strings"

	"github.com/zadykian/ws/internal/agekey"
)

// DeployPub is a host agent's deploy key, which the host's setup writes, 0644, with a TPM or
// without one.
const DeployPub = "/var/lib/ws/keys/host/deploy.pub"

// Keeper is what a host's setup leaves for add: its keeper's recipient, which opens its guests'
// values, and its agent's deploy key, which fetches them.
type Keeper struct {
	Recipient, DeployKey string
}

// KeeperOf reads a host's keeper.pub and deploy.pub from their texts. A deploy key keeps its type
// and base64 alone, as gh lists it.
func KeeperOf(pub, deploy []byte) (Keeper, error) {
	r := strings.TrimSuffix(string(pub), "\n")
	if !agekey.Recipient.MatchString(r) {
		return Keeper{}, fmt.Errorf("%s holds no age recipient", agekey.KeeperPub)
	}
	f := strings.Fields(string(deploy))
	if len(f) < 2 || !deployKeyForm.MatchString(f[0]+" "+f[1]) {
		return Keeper{}, fmt.Errorf("%s holds no key of the form ecdsa-sha2-nistp256 BASE64", DeployPub)
	}
	return Keeper{Recipient: r, DeployKey: f[0] + " " + f[1]}, nil
}
