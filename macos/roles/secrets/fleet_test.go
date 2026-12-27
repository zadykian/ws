package secrets_test

import (
	"bytes"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/zadykian/ws/macos/roles/secrets"
)

func newIdentity(t *testing.T) *age.X25519Identity {
	t.Helper()
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// The fleet key's file opens by the Nano's identity or the backup's, and by no other key: a host's
// is not among them.
func TestFleetOpensByTheNanoAndTheBackupAlone(t *testing.T) {
	t.Parallel()
	nano, backup, host := newIdentity(t), newIdentity(t), newIdentity(t)
	a := secrets.PluginAge{}
	id, file, err := secrets.NewFleet(a, nano.Recipient().String(), backup.Recipient().String())
	if err != nil {
		t.Fatal(err)
	}
	for name, key := range map[string]*age.X25519Identity{"nano": nano, "backup": backup} {
		plain, err := a.Decrypt(file, []string{key.String()})
		if err != nil || string(plain) != id.String()+"\n" {
			t.Errorf("%s: the file opens to %d bytes, %v; want the fleet key", name, len(plain), err)
		}
	}
	if _, err := a.Decrypt(file, []string{host.String()}); err == nil {
		t.Error("a host's key opens the fleet key's file")
	}
}

// The file is armored text, and holds no identity in the clear.
func TestFleetFileHoldsNoIdentity(t *testing.T) {
	t.Parallel()
	_, file, err := secrets.NewFleet(secrets.PluginAge{}, newIdentity(t).Recipient().String(), newIdentity(t).Recipient().String())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(file, []byte("-----BEGIN AGE ENCRYPTED FILE-----\n")) || bytes.Contains(file, []byte("AGE-SECRET-KEY-1")) {
		t.Errorf("the fleet key's file is no armored age file, or holds an identity:\n%s", file)
	}
}

// With no plugin client, a plugin's recipient or identity runs nothing, and an error quotes no
// identity.
func TestPluginAgeWithoutAClientTakesX25519Alone(t *testing.T) {
	t.Parallel()
	a := secrets.PluginAge{}
	if _, err := a.Encrypt([]byte("x"), []string{"age1tag1qwe0kafsjrar4txm6heqnhpfuggzr0gvznz7fvygxrlq90u5mq2pysxtw6h"}); err == nil {
		t.Error("PluginAge with no client seals to a plugin's recipient")
	}
	id := "AGE-PLUGIN-YUBIKEY-1QQSECRET"
	if _, err := a.Decrypt(nil, []string{id}); err == nil || strings.Contains(err.Error(), id) {
		t.Errorf("PluginAge with no client opens by a plugin's identity: %v", err)
	}
}
