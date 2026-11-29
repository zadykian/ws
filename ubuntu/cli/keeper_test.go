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

func TestKeeperKeyChecksThenMakesTheKeeper(t *testing.T) {
	m := effecttest.NewMachine()
	m.Dirs["/var/lib/ws"] = 0o755
	m.Results["systemd-creds encrypt --with-key=host --name=ws-keeper - -"] = effecttest.Result{Out: []byte("sealed")}
	run := func(args ...string) error {
		c := newKeeperCmd(enginecli.Env{Machine: m})
		c.SetArgs(append([]string{"key"}, args...))
		c.SetOut(io.Discard)
		c.SetErr(io.Discard)
		return c.Execute()
	}
	err := run("--check")
	if !errors.Is(err, enginecli.ErrDue) || !strings.Contains(err.Error(), secrets.KeeperCred) || len(m.Inputs) != 0 {
		t.Fatalf("key --check = %v, inputs %d; want the keeper due and none made", err, len(m.Inputs))
	}
	if err := run(); err != nil || len(m.Inputs) != 1 {
		t.Fatalf("key = %v, inputs %d; want one identity sealed", err, len(m.Inputs))
	}
	open := "systemd-creds decrypt --name=ws-keeper --newline=no " + secrets.KeeperCred + " -"
	m.Results[open] = effecttest.Result{Out: []byte(m.Inputs[0])}
	if err := run("--check"); err != nil {
		t.Errorf("key --check after a run = %v, want nothing due", err)
	}
	if !agekey.Recipient.Match(m.Files[agekey.KeeperPub][:len(m.Files[agekey.KeeperPub])-1]) {
		t.Errorf("%s holds %q, want a recipient", agekey.KeeperPub, m.Files[agekey.KeeperPub])
	}
}
