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

// The build takes its tools from the mise of the host's tree.
func TestCaddyBuildChecksByTheHostsGo(t *testing.T) {
	m := effecttest.NewMachine()
	m.Packages = effecttest.Packages{"caddy": {Version: "2.0.1", Status: "ii"}}
	for line, out := range map[string]string{
		"/usr/local/bin/mise -C /opt/ws/ubuntu/host which go":      "/go/bin/go\n",
		"env GOENV=off GOTOOLCHAIN=local /go/bin/go env GOVERSION": "go1.0.1\n",
		"dpkg-divert --truename /usr/bin/caddy":                    "/usr/bin/caddy\n",
	} {
		m.Results[line] = effecttest.Result{Out: []byte(out)}
	}
	c := newCaddyCmd(enginecli.Env{Machine: m}, &effecttest.Units{})
	c.SetArgs([]string{"build", "--check"})
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	if err := c.Execute(); !errors.Is(err, enginecli.ErrDue) || !strings.Contains(err.Error(), "build Caddy v2.0.1") {
		t.Errorf("build --check = %v, want the build due", err)
	}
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

// ws ubuntu host ca prints the root that caddy root made, as a profile of the host's name.
func TestCAPrintsTheRootAsAProfile(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files["/etc/hostname"] = []byte("box\n")
	m.Results["systemd-creds encrypt --with-key=host --name=caddy-root-key - -"] = effecttest.Result{Out: []byte("sealed")}
	ca := func() (string, error) {
		var out strings.Builder
		c := newCACmd(enginecli.Env{Machine: m})
		c.SilenceUsage = true
		c.SetArgs(nil)
		c.SetOut(&out)
		c.SetErr(io.Discard)
		err := c.Execute()
		return out.String(), err
	}
	if out, err := ca(); err == nil || !strings.Contains(err.Error(), "ws ubuntu host setup makes it") || out != "" {
		t.Errorf("ca before the root = %q, %v; want the setup named", out, err)
	}
	if err := caddyRoot(m); err != nil {
		t.Fatal(err)
	}
	out, err := ca()
	if err != nil || !strings.Contains(out, "<string>com.github.zadykian.ws.root.box</string>") || !strings.Contains(out, "<string>com.apple.security.root</string>") {
		t.Errorf("ca = %v:\n%s", err, out)
	}
}
