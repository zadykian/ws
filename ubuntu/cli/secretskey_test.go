package cli

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/agekey"
	"github.com/zadykian/ws/ubuntu/roles/secrets"
)

func TestSecretsKeyMakeChecksThenMakesTheSecretsKey(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Dirs["/var/lib/ws"] = 0o755
	m.Results["systemd-creds encrypt --with-key=host --name=ws-secrets-key - -"] = effecttest.Result{Out: []byte("sealed")}
	run := func(args ...string) error {
		c := newSecretsKeyCmd(enginecli.Env{Machine: m})
		c.SetArgs(append([]string{"make"}, args...))
		c.SetOut(io.Discard)
		c.SetErr(io.Discard)
		return c.Execute()
	}
	err := run("--check")
	if !errors.Is(err, enginecli.ErrDue) || !strings.Contains(err.Error(), secrets.KeyCred) || len(m.Inputs) != 0 {
		t.Fatalf("make --check = %v, inputs %d; want the secrets key due and none made", err, len(m.Inputs))
	}
	if err := run(); err != nil || len(m.Inputs) != 1 {
		t.Fatalf("make = %v, inputs %d; want one identity sealed", err, len(m.Inputs))
	}
	open := "systemd-creds decrypt --name=ws-secrets-key --newline=no " + secrets.KeyCred + " -"
	m.Results[open] = effecttest.Result{Out: []byte(m.Inputs[0])}
	if err := run("--check"); err != nil {
		t.Errorf("make --check after a run = %v, want nothing due", err)
	}
	if !agekey.Recipient.Match(m.Files[agekey.SecretsKeyPub][:len(m.Files[agekey.SecretsKeyPub])-1]) {
		t.Errorf("%s holds %q, want a recipient", agekey.SecretsKeyPub, m.Files[agekey.SecretsKeyPub])
	}
}

// runFleet runs secrets-key fleet as root, with the console and stdin, and returns its output.
func runFleet(m *effecttest.Machine, terminal bool, stdin string) (string, error) {
	p := clitest.Env()
	p.Machine, p.Euid, p.Console = m, 0, &clitest.Console{Terminal: terminal}
	c := newSecretsKeyCmd(p)
	var out bytes.Buffer
	c.SetArgs([]string{"fleet"})
	c.SetIn(strings.NewReader(stdin))
	c.SetOut(&out)
	c.SetErr(io.Discard)
	err := c.Execute()
	return out.String(), err
}

// The identities come from enroll on standard input, never from a person's typing.
func TestSecretsKeyFleetRefusesATerminal(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Dirs[secrets.KeyDir] = 0o755
	_, err := runFleet(m, true, "")
	var usage engine.UsageError
	if !errors.As(err, &usage) || !strings.Contains(err.Error(), "ws macos servers enroll") || len(m.Calls) != 0 {
		t.Errorf("fleet on a terminal = %v, calls %q; want a usage error that names enroll", err, m.Calls)
	}
}

func TestSecretsKeyFleetSealsWhatStandardInputSends(t *testing.T) {
	t.Parallel()
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	m.Dirs[secrets.KeyDir] = 0o755
	m.Results["systemd-creds encrypt --with-key=host --name=ws-fleet-key - -"] = effecttest.Result{Out: []byte("sealed")}
	out, err := runFleet(m, false, id.String()+"\n")
	if err != nil || out != "the fleet key is sealed\n" || len(m.Inputs) != 1 || m.Inputs[0] != id.String()+"\n" {
		t.Fatalf("fleet = %q, %v; want the identity sealed", out, err)
	}
	m.Results["systemd-creds decrypt --name=ws-fleet-key --newline=no "+secrets.FleetCred+" -"] = effecttest.Result{Out: []byte(m.Inputs[0])}
	if out, err := runFleet(m, false, id.String()+"\n"); err != nil || out != "the fleet key is unchanged\n" || len(m.Inputs) != 1 {
		t.Errorf("fleet again = %q, %v; want nothing sealed", out, err)
	}
}

func TestSecretsKeyFleetRefusesAUserButRoot(t *testing.T) {
	t.Parallel()
	p := clitest.Env()
	c := newSecretsKeyCmd(p)
	c.SetArgs([]string{"fleet"})
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	if err := c.Execute(); err == nil || !strings.Contains(err.Error(), "as root") {
		t.Errorf("fleet as uid %d = %v, want a refusal", p.Euid, err)
	}
}
