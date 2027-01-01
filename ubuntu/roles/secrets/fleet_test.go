package secrets_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/roles/secrets"
)

const fleetOpen = "systemd-creds decrypt --name=ws-fleet-key --newline=no " + secrets.FleetCred + " -"

// fleetLines makes n identities and returns them, one a line, as the Mac sends them.
func fleetLines(t *testing.T, n int) string {
	t.Helper()
	var b strings.Builder
	for range n {
		id, err := age.GenerateX25519Identity()
		if err != nil {
			t.Fatal(err)
		}
		b.WriteString(id.String() + "\n")
	}
	return b.String()
}

// fleetMachine is a host with its secrets key's directory, whose systemd-creds seals the fleet key
// by key to a made-up text.
func fleetMachine(key string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Dirs["/var/lib/ws"], m.Dirs[secrets.KeyDir] = 0o755, 0o755
	m.Results["systemd-creds encrypt --with-key="+key+" --name=ws-fleet-key - -"] = effecttest.Result{Out: []byte("fleet-sealed")}
	return m
}

// The identities are sealed as sent, by the host's key and its TPM where it has one, into a file of
// root's alone.
func TestFleetIsSealedByTheFactsKey(t *testing.T) {
	t.Parallel()
	for tpm, key := range map[bool]string{false: "host", true: "host+tpm2"} {
		m := fleetMachine(key)
		if tpm {
			m.Files[kind.TPMDevice] = nil
		}
		in := fleetLines(t, 2)
		changed, err := secrets.SealFleet(context.Background(), m, []byte(in))
		if err != nil || !changed {
			t.Fatalf("tpm %v: seal = %v, %v; want a change", tpm, changed, err)
		}
		if len(m.Inputs) != 1 || m.Inputs[0] != in {
			t.Errorf("tpm %v: encrypt's input differs from what was sent", tpm)
		}
		if string(m.Files[secrets.FleetCred]) != "fleet-sealed" || m.Modes[secrets.FleetCred] != 0o600 {
			t.Errorf("tpm %v: %s holds %q at %o, want the seal at 0600", tpm, secrets.FleetCred, m.Files[secrets.FleetCred], m.Modes[secrets.FleetCred])
		}
	}
}

// A second enroll sends the same identities, and the host writes nothing.
func TestFleetThatMatchesTheSealedOneWritesNothing(t *testing.T) {
	t.Parallel()
	m := fleetMachine("host")
	in := fleetLines(t, 1)
	m.Files[secrets.FleetCred], m.Modes[secrets.FleetCred] = []byte("fleet-sealed"), 0o600
	m.Results[fleetOpen] = effecttest.Result{Out: []byte(in)}
	changed, err := secrets.SealFleet(context.Background(), m, []byte(in))
	if err != nil || changed || len(m.Inputs) != 0 {
		t.Errorf("seal = %v, %v, %d inputs; want nothing sealed", changed, err, len(m.Inputs))
	}
}

// A cred that does not open, or holds others, is sealed anew from what the Mac sends.
func TestFleetOverACredThatDoesNotOpenSealsAnew(t *testing.T) {
	t.Parallel()
	for name, res := range map[string]effecttest.Result{
		"refused": {Err: errors.New("the seal does not open")},
		"another": {Out: []byte("AGE-SECRET-KEY-OF-ANOTHER\n")},
	} {
		m := fleetMachine("host")
		m.Files[secrets.FleetCred], m.Modes[secrets.FleetCred] = []byte("old"), 0o600
		m.Results[fleetOpen] = res
		in := fleetLines(t, 2)
		changed, err := secrets.SealFleet(context.Background(), m, []byte(in))
		if err != nil || !changed || string(m.Files[secrets.FleetCred]) != "fleet-sealed" {
			t.Errorf("%s: seal = %v, %v, cred %q; want it sealed anew", name, changed, err, m.Files[secrets.FleetCred])
		}
	}
}

// Input other than one or two identities is refused, and the error quotes none of it.
func TestFleetRefusesInputButOneOrTwoIdentities(t *testing.T) {
	t.Parallel()
	recipient, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]string{
		"empty":      "",
		"blank":      "\n",
		"three":      fleetLines(t, 3),
		"recipient":  recipient.Recipient().String() + "\n",
		"noise":      fleetLines(t, 1) + "NOISE-OF-THE-INPUT\n",
		"blank line": "\n" + fleetLines(t, 1),
		"too long":   fleetLines(t, 1) + strings.Repeat("A", secrets.FleetMax),
	} {
		m := fleetMachine("host")
		changed, err := secrets.SealFleet(context.Background(), m, []byte(in))
		if err == nil || changed || len(m.Calls) != 0 {
			t.Errorf("%s: seal = %v, %v, calls %q; want a refusal before any call", name, changed, err, m.Calls)
			continue
		}
		if strings.Contains(err.Error(), "AGE-SECRET-KEY") || strings.Contains(err.Error(), "NOISE") || strings.Contains(err.Error(), "age1") {
			t.Errorf("%s: the refusal quotes the input: %v", name, err)
		}
	}
}

// The seal's directory needs no setup before it, and a link in its place is refused before a key is
// sealed through it.
func TestFleetMakesItsDirectory(t *testing.T) {
	t.Parallel()
	in := []byte(fleetLines(t, 1))
	m := fleetMachine("host")
	delete(m.Dirs, "/var/lib/ws")
	delete(m.Dirs, secrets.KeyDir)
	m.Dirs["/var/lib"] = 0o755
	changed, err := secrets.SealFleet(context.Background(), m, in)
	if err != nil || !changed || string(m.Files[secrets.FleetCred]) != "fleet-sealed" {
		t.Fatalf("seal = %v, %v, cred %q; want it sealed", changed, err, m.Files[secrets.FleetCred])
	}
	for _, dir := range []string{"/var/lib/ws", secrets.KeyDir} {
		if m.Dirs[dir] != 0o755 || m.Owners[dir] != [2]int{} {
			t.Errorf("%s has mode %o, owner %v; want root's 755", dir, m.Dirs[dir], m.Owners[dir])
		}
	}
	m = fleetMachine("host")
	delete(m.Dirs, secrets.KeyDir)
	m.Dirs["/srv/keys"], m.Links[secrets.KeyDir] = 0o755, "/srv/keys"
	if changed, err := secrets.SealFleet(context.Background(), m, in); err == nil || changed || len(m.Inputs) != 0 {
		t.Errorf("seal through a link = %v, %v, %d inputs; want a refusal and none sealed", changed, err, len(m.Inputs))
	}
}
