package check_test

import (
	"crypto/rsa"
	"errors"
	"math/big"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/zadykian/ws/engine/core/check"
)

func TestParsePub(t *testing.T) {
	t.Parallel()
	good := []string{
		"ssh-ed25519", "ssh-rsa", "sk-ssh-ed25519@openssh.com", "sk-ecdsa-sha2-nistp256@openssh.com",
		"ecdsa-sha2-nistp256", "ecdsa-sha2-nistp384", "ecdsa-sha2-nistp521",
	}
	for _, typ := range good {
		key, err := check.ParsePub(typ + " AAAA+/==\n")
		if err != nil || key.Type != typ || key.Base64 != "AAAA+/==" || key.String() != typ+" AAAA+/==" {
			t.Errorf("%s: ParsePub = %+v, %v", typ, key, err)
		}
	}
	if key, err := check.ParsePub("\n  ssh-ed25519 AAAAC3Nza\tme@mac\n\n"); err != nil || key.String() != "ssh-ed25519 AAAAC3Nza" {
		t.Errorf("a comment and blank lines: ParsePub = %+v, %v", key, err)
	}
	notKey := map[string]string{
		"two keys":    "ssh-ed25519 AAAA\nssh-ed25519 BBBB\n",
		"private key": "-----BEGIN OPENSSH PRIVATE KEY-----\nAAAA\n-----END OPENSSH PRIVATE KEY-----\n",
		"a type":      "ssh-ed25519\n",
		"bad base64":  "ssh-ed25519 AA*A\n",
		"other type":  "rsa AAAA\n",
		"empty":       "",
	}
	for name, text := range notKey {
		if _, err := check.ParsePub(text); !errors.Is(err, check.ErrNotAKey) {
			t.Errorf("%s: err = %v, want ErrNotAKey", name, err)
		}
	}
	if _, err := check.ParsePub("ssh-ed25519-cert-v01@openssh.com AAAA\n"); !errors.Is(err, check.ErrCertificate) {
		t.Errorf("a certificate: err = %v", err)
	}
	_, err := check.ParsePub("ssh-mldsa-65 AAAA\n")
	var typ check.TypeError
	if !errors.As(err, &typ) || typ.Type != "ssh-mldsa-65" {
		t.Errorf("a type that ws lacks: err = %v", err)
	}
}

// yubikey is a real key, whose fingerprint ssh-keygen -l printed.
const (
	yubikey      = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAICH5pNfWuuxyJlL78uxP6bArxz974NMiWW7FRsuSz1d3"
	yubikeyPrint = "SHA256:ny1pKDrKA3SGKzIYaQMN0UxAIuewGAQMR8GG8jaS2lI"
)

// rsaLine is the line of an RSA key whose modulus has that many bits. No private key fits it.
func rsaLine(t *testing.T, bits int) string {
	t.Helper()
	n := new(big.Int).Lsh(big.NewInt(1), uint(bits-1))
	pub, err := ssh.NewPublicKey(&rsa.PublicKey{N: n.SetBit(n, 0, 1), E: 65537})
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(string(ssh.MarshalAuthorizedKey(pub)), "\n")
}

func TestLoginKeyReadsTheKeysData(t *testing.T) {
	t.Parallel()
	if key, err := check.LoginKey(rsaLine(t, 1024)); err != nil {
		t.Errorf("an RSA key of 1024 bits: LoginKey = %v, %v; want it taken", key, err)
	}
	for _, line := range []string{yubikey, yubikey + " me@mac", yubikey + " the card, on a desk"} {
		if key, err := check.LoginKey(line); err != nil || key.String() != yubikey || key.Fingerprint() != yubikeyPrint {
			t.Errorf("LoginKey(%q) = %v, %v, fingerprint %s; want %s", line, key, err, key.Fingerprint(), yubikeyPrint)
		}
	}
	_, data, _ := strings.Cut(yubikey, " ")
	for name, tc := range map[string]struct {
		line string
		want error
	}{
		"empty":                   {"", check.ErrNotAKey},
		"an option":               {`from="10.0.0.0/8" ` + yubikey, check.ErrNotAKey},
		"two keys":                {yubikey + "\n" + yubikey, check.ErrNotAKey},
		"a line break at the end": {yubikey + " me\n", check.ErrNotAKey},
		"an escape in a comment":  {yubikey + " me\x1b[2J", check.ErrNotAKey},
		"a no-break space":        {"ssh-ed25519\u00a0" + data, check.ErrNotAKey},
		"data cut short":          {yubikey[:len(yubikey)-4], check.ErrKeyData},
		"data of another type":    {"ssh-rsa " + data, check.ErrKeyData},
		"no padding":              {"ssh-ed25519 AAAAC", check.ErrKeyData},
		"an RSA key too short":    {rsaLine(t, 1023), check.ErrShortRSA},
		"a certificate":           {"ssh-ed25519-cert-v01@openssh.com " + data, check.ErrCertificate},
	} {
		if key, err := check.LoginKey(tc.line); !errors.Is(err, tc.want) {
			t.Errorf("%s: LoginKey = %v, %v; want %v", name, key, err, tc.want)
		}
	}
	if got := (check.PublicKey{Type: "ssh-rsa", Base64: "AAAAC"}).Fingerprint(); got != "" {
		t.Errorf("a fingerprint of data that does not decode = %q, want none", got)
	}
}
