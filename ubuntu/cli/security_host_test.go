package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

// The host's sshd and its fail2ban are the guest's, and it holds the units of both.
func TestHostHoldsSecuritysUnits(t *testing.T) {
	t.Parallel()
	host := kind.Names(hostSpecs(t, effecttest.NewMachine()))
	for _, name := range []string{"keys/security-root", "guard/security-keys", "service/security-sshd"} {
		if !slices.Contains(host, name) {
			t.Errorf("the host lacks %s", name)
		}
	}
}

// WS_KEYS may hold any device's key. So the guard lets every key in, and fails a file that holds
// none.
func TestHostGuardLetsEachDevicesKeyIn(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ keys, want string }{
		"the Mac's key":     {keys: "ssh-ed25519 AAAA mac\n"},
		"two devices' keys": {keys: "ssh-ed25519 AAAA mac\necdsa-sha2-nistp256 AAAA ipad\n"},
		"another device's":  {keys: "ecdsa-sha2-nistp256 AAAA ipad\n"},
		"none":              {keys: "# no key\n", want: keysOfRoot + " holds no key"},
	} {
		m := securityMachine()
		m.Files[keysOfRoot] = []byte(c.keys)
		units := loadSpecs(t, kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: values.DefaultHost(), Side: "host", Self: selfPath})
		_, err := planned(t, units, "guard/security-keys")
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: plan = %v, want %q", name, err, c.want)
		}
	}
}
