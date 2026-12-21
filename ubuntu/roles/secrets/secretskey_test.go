package secrets_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/internal/agekey"
	"github.com/zadykian/ws/ubuntu/roles/secrets"
)

const secretsKeyOpen = "systemd-creds decrypt --name=ws-secrets-key --newline=no " + secrets.KeyCred + " -"

// secretsKeyMachine is a host whose systemd-creds seals the secrets key by key to a made-up text.
func secretsKeyMachine(key string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Dirs["/var/lib/ws"], m.Dirs[secrets.KeyDir] = 0o755, 0o755
	m.Results["systemd-creds encrypt --with-key="+key+" --name=ws-secrets-key - -"] = effecttest.Result{Out: []byte("sealed")}
	return m
}

// standing is a machine whose secrets key stands and opens to a new identity, with its recipient.
func standing(t *testing.T) (*effecttest.Machine, string) {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	m := secretsKeyMachine("host")
	m.Files[secrets.KeyCred], m.Modes[secrets.KeyCred] = []byte("sealed"), 0o600
	m.Results[secretsKeyOpen] = effecttest.Result{Out: []byte(id.String() + "\n")}
	r := id.Recipient().String()
	m.Files[agekey.SecretsKeyPub] = []byte(r + "\n")
	return m, r
}

// settle plans and applies the secrets key's resources once, and returns the headlines.
func settle(m *effecttest.Machine) ([]string, error) {
	var got []string
	for _, r := range secrets.Key(m) {
		cs, err := r.Plan(context.Background())
		if err != nil {
			return got, err
		}
		for _, c := range cs {
			got = append(got, step.Headline(c))
			if err := c.Apply(context.Background()); err != nil {
				return got, err
			}
		}
	}
	return got, nil
}

// A missing secrets key is made in memory. The host's key and its TPM seal it, or the key alone where there is none.
// Its recipient is written beside it, for anyone to read.
func TestSecretsKeyIsMadeWhereMissingByTheFactsKey(t *testing.T) {
	t.Parallel()
	for tpm, key := range map[bool]string{false: "host", true: "host+tpm2"} {
		m := secretsKeyMachine(key)
		if tpm {
			m.Files[kind.TPMDevice] = nil
		}
		got, err := settle(m)
		want := "make the secrets key " + secrets.KeyCred + ", sealed by the key " + key + ", and its " + agekey.SecretsKeyPub
		if err != nil || !slices.Equal(got, []string{want}) {
			t.Fatalf("tpm %v: run = %q, %v; want %q", tpm, got, err, want)
		}
		if len(m.Inputs) != 1 {
			t.Fatalf("inputs %d, want the identity alone", len(m.Inputs))
		}
		id, err := age.ParseX25519Identity(strings.TrimSpace(m.Inputs[0]))
		if err != nil {
			t.Fatal(err)
		}
		pub := string(m.Files[agekey.SecretsKeyPub])
		if pub != id.Recipient().String()+"\n" || m.Modes[agekey.SecretsKeyPub] != 0o644 || m.Modes[secrets.KeyCred] != 0o600 {
			t.Errorf("pub %q mode %o, secrets key mode %o", pub, m.Modes[agekey.SecretsKeyPub], m.Modes[secrets.KeyCred])
		}
	}
}

// A secrets key that opens to its recipient plans nothing, and its identity is discarded.
func TestSecretsKeyThatOpensPlansNothing(t *testing.T) {
	t.Parallel()
	m, _ := standing(t)
	if got, err := settle(m); err != nil || got != nil {
		t.Errorf("run = %q, %v; want none", got, err)
	}
}

func TestSecretsKeyWritesItsRecipientBack(t *testing.T) {
	t.Parallel()
	m, r := standing(t)
	delete(m.Files, agekey.SecretsKeyPub)
	got, err := settle(m)
	if err != nil || !slices.Equal(got, []string{"write " + agekey.SecretsKeyPub + " from the secrets key"}) {
		t.Fatalf("run = %q, %v", got, err)
	}
	if string(m.Files[agekey.SecretsKeyPub]) != r+"\n" {
		t.Errorf("pub %q, want %q", m.Files[agekey.SecretsKeyPub], r)
	}
}

// A secrets key that stands but does not open fails, names the reset and makes nothing. A new one would
// not open what the Mac sealed to the old recipient.
func TestSecretsKeyThatDoesNotOpenFailsAndMakesNothing(t *testing.T) {
	t.Parallel()
	for name, res := range map[string]effecttest.Result{
		"refused": {Err: errors.New("the seal does not open")},
		"garbled": {Out: []byte("no identity\n")},
	} {
		m, _ := standing(t)
		m.Results[secretsKeyOpen] = res
		got, err := settle(m)
		if err == nil || !strings.HasSuffix(err.Error(), secrets.Reset) || got != nil {
			t.Errorf("%s: run = %q, %v; want a failure that names the reset", name, got, err)
		}
		if len(m.Inputs) != 0 || string(m.Files[secrets.KeyCred]) != "sealed" {
			t.Errorf("%s: inputs %d, secrets key %q; want it kept and none made", name, len(m.Inputs), m.Files[secrets.KeyCred])
		}
	}
}

// A link fails by name before the decrypt, so its target never reads as a key that needs the reset.
func TestSecretsKeyRefusesALink(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		path  string
		noKey bool
	}{
		"the key":                {path: secrets.KeyCred},
		"its .pub":               {path: agekey.SecretsKeyPub},
		"a .pub without its key": {path: agekey.SecretsKeyPub, noKey: true},
	} {
		m, _ := standing(t)
		m.Files["/srv/target"], m.Links[tc.path] = m.Files[tc.path], "/srv/target"
		delete(m.Files, tc.path)
		if tc.noKey {
			delete(m.Files, secrets.KeyCred)
		}
		got, err := settle(m)
		if err == nil || !strings.Contains(err.Error(), tc.path+" is a link to /srv/target: ") || got != nil {
			t.Errorf("a link at %s: run = %q, %v; want it refused by name", name, got, err)
		}
		if slices.Contains(m.Calls, "run "+secretsKeyOpen) || len(m.Inputs) != 0 {
			t.Errorf("a link at %s: calls %q, want no decrypt and no new key", name, m.Calls)
		}
	}
}

func TestSecretsKeySetsItsModesBack(t *testing.T) {
	t.Parallel()
	m, _ := standing(t)
	m.Modes[secrets.KeyCred], m.Modes[agekey.SecretsKeyPub] = 0o644, 0o600
	got, err := settle(m)
	want := []string{
		"set owner 0:0 and mode 600 of " + secrets.KeyCred,
		"set owner 0:0 and mode 644 of " + agekey.SecretsKeyPub,
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("run = %q, %v; want %q", got, err, want)
	}
	if m.Modes[secrets.KeyCred] != 0o600 || m.Modes[agekey.SecretsKeyPub] != 0o644 {
		t.Errorf("modes %o and %o, want 600 and 644", m.Modes[secrets.KeyCred], m.Modes[agekey.SecretsKeyPub])
	}
}
