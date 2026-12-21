package secrets_test

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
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
	if _, err := a.Encrypt([]byte("x"), []string{"age1yubikey1qgf6zfmd"}); err == nil {
		t.Error("PluginAge with no client seals to a plugin's recipient")
	}
	id := "AGE-PLUGIN-YUBIKEY-1QQSECRET"
	if _, err := a.Decrypt(nil, []string{id}); err == nil || strings.Contains(err.Error(), id) {
		t.Errorf("PluginAge with no client opens by a plugin's identity: %v", err)
	}
}

// fleetClone is a clone whose fleet.age is sealed to nano and gives fnox.toml's recipient fleet, on
// a Mac whose key file holds nano's identity among comments.
func fleetClone(t *testing.T, nano *age.X25519Identity) (*secrets.Clone, *age.X25519Identity) {
	t.Helper()
	backup := newIdentity(t).Recipient().String()
	id, file, err := secrets.NewFleet(secrets.PluginAge{}, nano.Recipient().String(), backup)
	if err != nil {
		t.Fatal(err)
	}
	text, err := secrets.Start(nano.Recipient().String(), backup, id.Recipient().String())
	if err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	m.Files["/c/repo/"+secrets.SharedFile] = text
	m.Files["/c/repo/"+secrets.FleetFile] = file
	m.Files["/h/age.txt"] = []byte("# the Nano's stub\n" + nano.String() + "\n")
	return &secrets.Clone{M: m, Dir: "/c/repo"}, id
}

func TestOpenFleetOpensByTheKeyFilesIdentities(t *testing.T) {
	t.Parallel()
	c, want := fleetClone(t, newIdentity(t))
	id, err := secrets.OpenFleet(c, secrets.PluginAge{}, "/h/age.txt")
	if err != nil || id.String() != want.String() {
		t.Errorf("OpenFleet gives another identity, or %v", err)
	}
}

// fleetRecipient puts line in place of that of the recipient fleet in the clone's fnox.toml.
func fleetRecipient(m *effecttest.Machine, line string) {
	const file = "/c/repo/" + secrets.SharedFile
	m.Files[file] = regexp.MustCompile(`(?m)^fleet = .*\n`).ReplaceAll(m.Files[file], []byte(line))
}

// A refusal says what to run, and quotes no identity. A key that fnox.toml does not name is refused
// too: a host that took it would open no shared value.
func TestOpenFleetRefuses(t *testing.T) {
	t.Parallel()
	nano := newIdentity(t)
	for name, c := range map[string]struct {
		set  func(m *effecttest.Machine)
		want string
	}{
		"no fleet.age":       {func(m *effecttest.Machine) { delete(m.Files, "/c/repo/"+secrets.FleetFile) }, "fleet.age is gone: restore it"},
		"no fnox.toml":       {func(m *effecttest.Machine) { delete(m.Files, "/c/repo/"+secrets.SharedFile) }, "run ws macos secrets init"},
		"no recipient fleet": {func(m *effecttest.Machine) { fleetRecipient(m, "") }, "fnox.toml has no recipient fleet: run ws macos secrets init first"},
		"another recipient": {func(m *effecttest.Machine) { fleetRecipient(m, "fleet = \""+fleetKey+"\"\n") },
			"fleet.age holds another key than the recipient fleet of fnox.toml: drop that recipient by a pull request, then run ws macos secrets init"},
		"no identity":         {func(m *effecttest.Machine) { m.Files["/h/age.txt"] = []byte("# none\n") }, "holds no age identity"},
		"another Nano's":      {func(m *effecttest.Machine) { m.Files["/h/age.txt"] = []byte(newIdentity(t).String()) }, "cannot open fleet.age"},
		"a file of no age":    {func(m *effecttest.Machine) { m.Files["/c/repo/"+secrets.FleetFile] = []byte("x") }, "cannot open fleet.age"},
		"no key file to read": {func(m *effecttest.Machine) { delete(m.Files, "/h/age.txt") }, "cannot read fnox's key file"},
	} {
		clone, _ := fleetClone(t, nano)
		c.set(clone.M.(*effecttest.Machine))
		_, err := secrets.OpenFleet(clone, secrets.PluginAge{}, "/h/age.txt")
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "AGE-SECRET-KEY-1") {
			t.Errorf("%s: OpenFleet gives %v, want %q", name, err, c.want)
		}
	}
}
