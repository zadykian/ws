package cli

import (
	"errors"
	"io"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/caddy"
)

// caddyRoot runs ws ubuntu host caddy root with args on m.
func caddyRoot(m *effecttest.Machine, args ...string) error {
	c := newCaddyCmd(enginecli.Env{Machine: m}, &effecttest.Units{})
	c.SetArgs(append([]string{"root"}, args...))
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	return c.Execute()
}

// The root's zone is the host's name, which the command reads from /etc/hostname.
func TestCaddyRootChecksThenMakesTheRootOfTheHostsName(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files["/etc/hostname"] = []byte("box\n")
	m.Results["systemd-creds encrypt --with-key=host --name=caddy-root-key - -"] = effecttest.Result{Out: []byte("sealed")}
	if err := caddyRoot(m, "--check"); !errors.Is(err, enginecli.ErrDue) || !strings.Contains(err.Error(), "box.internal") || len(m.Inputs) != 0 {
		t.Fatalf("root --check = %v, inputs %d; want the root due and none made", err, len(m.Inputs))
	}
	if err := caddyRoot(m); err != nil || len(m.Inputs) != 1 {
		t.Fatalf("root = %v, inputs %d; want one key sealed", err, len(m.Inputs))
	}
	m.Results["systemd-creds decrypt --name=caddy-root-key --newline=no "+caddy.KeyPath+" -"] = effecttest.Result{Out: []byte(m.Inputs[0])}
	if err := caddyRoot(m, "--check"); err != nil {
		t.Errorf("root --check after a run = %v, want nothing due", err)
	}
}

func TestCaddyRootRefusesAnEmptyHostsName(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files["/etc/hostname"] = []byte("\n")
	if err := caddyRoot(m); err == nil || !strings.Contains(err.Error(), "/etc/hostname is empty") || len(m.Inputs) != 0 {
		t.Errorf("root = %v, want the empty name refused", err)
	}
}
