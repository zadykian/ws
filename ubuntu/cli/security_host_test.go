package cli

import (
	"bytes"
	"crypto/ed25519"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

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

// madeUpKey returns a made-up ed25519 key of seed as authorized_keys takes it, and its fingerprint.
func madeUpKey(t *testing.T, seed byte) (line, fingerprint string) {
	pub, err := ssh.NewPublicKey(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, ed25519.SeedSize)).Public())
	if err != nil {
		t.Fatal(err)
	}
	return string(ssh.MarshalAuthorizedKey(pub)), ssh.FingerprintSHA256(pub)
}

// A host keeps its guests' secrets, so the Mac's key alone logs in as its root: the guard fails a
// second key, and an unset WS_SECURITY_MAC_KEY_FINGERPRINT.
func TestHostGuardLetsTheMacsKeyAlone(t *testing.T) {
	t.Parallel()
	mac, macPrint := madeUpKey(t, 1)
	ipad, _ := madeUpKey(t, 2)
	for name, c := range map[string]struct{ value, keys, want string }{
		"the Mac's key":  {value: macPrint, keys: mac},
		"a second key":   {value: macPrint, keys: mac + ipad, want: "line 2 of " + keysOfRoot},
		"no value":       {keys: mac, want: "Set WS_SECURITY_MAC_KEY_FINGERPRINT in /etc/ws/values.yml"},
		"another device": {value: macPrint, keys: ipad, want: "another fingerprint than " + macPrint},
	} {
		h, err := values.ParseHost([]byte("WS_SECURITY_MAC_KEY_FINGERPRINT: '" + c.value + "'\n"))
		if err != nil {
			t.Fatal(err)
		}
		m := securityMachine()
		m.Files[keysOfRoot] = []byte(c.keys)
		units := loadSpecs(t, kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: h, Side: "host", Self: selfPath})
		_, err = guardOf(t, units).Plan(t.Context())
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
