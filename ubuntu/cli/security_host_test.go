package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/values"
)

// The host's sshd and its fail2ban are the guest's, and it holds the units of both.
func TestHostHoldsSecuritysUnits(t *testing.T) {
	t.Parallel()
	host := hostSpecs(t, effecttest.NewMachine())
	for _, name := range []string{"guard/security-keys", "service/security-sshd"} {
		if _, ok := host[name]; !ok {
			t.Errorf("the host lacks %s", name)
		}
	}
}

// A host's root takes the GitHub account's keys, the Mac's and the iPad's alike. So the guard
// lets every key in, and fails a file that holds none.
func TestHostGuardLetsTheAccountsKeysIn(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ keys, want string }{
		"the Mac's key":    {keys: "ssh-ed25519 AAAA mac\n"},
		"the account's":    {keys: "ssh-ed25519 AAAA mac\necdsa-sha2-nistp256 AAAA ipad\n"},
		"another device's": {keys: "ecdsa-sha2-nistp256 AAAA ipad\n"},
		"none":             {keys: "# no key\n", want: keysOfRoot + " holds no key"},
	} {
		m := securityMachine()
		m.Files[keysOfRoot] = []byte(c.keys)
		units := loadSpecs(t, kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: values.DefaultHost(), Side: "host", Self: selfPath})
		_, err := guardOf(t, units).Plan(t.Context())
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: plan = %v, want %q", name, err, c.want)
		}
	}
}

// guardOf returns the lockout guard of units.
func guardOf(t *testing.T, units []kind.Unit) step.Step {
	for _, u := range units {
		if u.Name == "guard/security-keys" {
			return u.Step
		}
	}
	t.Fatal("no guard/security-keys")
	return nil
}
