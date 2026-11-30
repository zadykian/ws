package cli

import (
	"errors"
	"io"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/agekey"
	"github.com/zadykian/ws/ubuntu/roles/secrets"
)

func TestSecretsKeyMakeChecksThenMakesTheSecretsKey(t *testing.T) {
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
