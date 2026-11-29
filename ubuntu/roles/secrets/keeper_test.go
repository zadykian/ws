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

const keeperOpen = "systemd-creds decrypt --name=ws-keeper --newline=no " + secrets.KeeperCred + " -"

// keeperMachine is a host whose systemd-creds seals the keeper by key to a made-up text.
func keeperMachine(key string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Dirs["/var/lib/ws"], m.Dirs[secrets.KeeperDir] = 0o755, 0o755
	m.Results["systemd-creds encrypt --with-key="+key+" --name=ws-keeper - -"] = effecttest.Result{Out: []byte("sealed")}
	return m
}

// standing is a machine whose keeper stands and opens to a new identity, with its recipient.
func standing(t *testing.T) (*effecttest.Machine, string) {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	m := keeperMachine("host")
	m.Files[secrets.KeeperCred], m.Modes[secrets.KeeperCred] = []byte("sealed"), 0o600
	m.Results[keeperOpen] = effecttest.Result{Out: []byte(id.String() + "\n")}
	r := id.Recipient().String()
	m.Files[agekey.KeeperPub] = []byte(r + "\n")
	return m, r
}

// settle plans and applies the keeper's resources once, and returns the headlines.
func settle(m *effecttest.Machine) ([]string, error) {
	var got []string
	for _, r := range secrets.Keeper(m) {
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

// A missing keeper is made in memory, sealed by the TPM and the host's key where the host has a
// TPM and by the host's alone where not. Its recipient is written beside it, for anyone to read.
func TestKeeperIsMadeWhereMissingByTheFactsKey(t *testing.T) {
	for tpm, key := range map[bool]string{false: "host", true: "host+tpm2"} {
		m := keeperMachine(key)
		if tpm {
			m.Files[kind.TPMDevice] = nil
		}
		got, err := settle(m)
		want := "make the keeper " + secrets.KeeperCred + ", sealed by the key " + key + ", and its " + agekey.KeeperPub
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
		pub := string(m.Files[agekey.KeeperPub])
		if pub != id.Recipient().String()+"\n" || m.Modes[agekey.KeeperPub] != 0o644 || m.Modes[secrets.KeeperCred] != 0o600 {
			t.Errorf("pub %q mode %o, keeper mode %o", pub, m.Modes[agekey.KeeperPub], m.Modes[secrets.KeeperCred])
		}
	}
}

// A keeper that opens to its recipient plans nothing, and its identity is discarded.
func TestKeeperThatOpensPlansNothing(t *testing.T) {
	m, _ := standing(t)
	if got, err := settle(m); err != nil || got != nil {
		t.Errorf("run = %q, %v; want none", got, err)
	}
}

func TestKeeperWritesItsRecipientBack(t *testing.T) {
	m, r := standing(t)
	delete(m.Files, agekey.KeeperPub)
	got, err := settle(m)
	if err != nil || !slices.Equal(got, []string{"write " + agekey.KeeperPub + " from the keeper"}) {
		t.Fatalf("run = %q, %v", got, err)
	}
	if string(m.Files[agekey.KeeperPub]) != r+"\n" {
		t.Errorf("pub %q, want %q", m.Files[agekey.KeeperPub], r)
	}
}

// A keeper that stands but does not open fails, names the reset and makes nothing: a new one would
// no longer open what the Mac sealed to the old recipient.
func TestKeeperThatDoesNotOpenFailsAndMakesNothing(t *testing.T) {
	for name, res := range map[string]effecttest.Result{
		"refused": {Err: errors.New("the seal does not open")},
		"garbled": {Out: []byte("no identity\n")},
	} {
		m, _ := standing(t)
		m.Results[keeperOpen] = res
		got, err := settle(m)
		if err == nil || !strings.HasSuffix(err.Error(), secrets.Reset) || got != nil {
			t.Errorf("%s: run = %q, %v; want a failure that names the reset", name, got, err)
		}
		if len(m.Inputs) != 0 || string(m.Files[secrets.KeeperCred]) != "sealed" {
			t.Errorf("%s: inputs %d, keeper %q; want it kept and none made", name, len(m.Inputs), m.Files[secrets.KeeperCred])
		}
	}
}
