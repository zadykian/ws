package cli

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/caddy"
)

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
	c := newCaddyCmd(enginecli.Env{Machine: m})
	c.SetArgs([]string{"build", "--check"})
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	if err := c.Execute(); !errors.Is(err, enginecli.ErrDue) || !strings.Contains(err.Error(), "build Caddy v2.0.1") {
		t.Errorf("build --check = %v, want the build due", err)
	}
}

// runCaddyCheck runs ws ubuntu host caddy check on m, a host named box.
func runCaddyCheck(m *effecttest.Machine) (int, string, string) {
	m.Files["/etc/hostname"] = []byte("box\n")
	p := fakeProcess()
	p.Machine, p.Euid = m, 0
	return runWs(p, "", "ubuntu", "host", "caddy", "check")
}

// The doctor stays green on a host that no run under the secrets has reached yet.
func TestCaddyCheckPassesWithNoTokenSealed(t *testing.T) {
	if status, stdout, stderr := runCaddyCheck(effecttest.NewMachine()); status != 0 || !strings.Contains(stdout, "caddy: off, as no DNS token") {
		t.Errorf("status = %d, stdout %q, stderr %q; want Caddy said to be off", status, stdout, stderr)
	}
}

// A value that does not read is a fail of its own, never a check of the default's zone.
func TestCaddyCheckRefusesABadValue(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte("WS_DOMAIN: bad\n")
	if status, _, stderr := runCaddyCheck(m); status != 1 || !strings.Contains(stderr, "WS_DOMAIN") {
		t.Errorf("status = %d, stderr %q; want WS_DOMAIN refused", status, stderr)
	}
}

// Once a token is sealed, the check asks the slot address of the values for the zone under
// WS_DOMAIN, and a fault fails it.
func TestCaddyCheckAsksForTheZoneOnceATokenIsSealed(t *testing.T) {
	for _, tc := range []struct {
		name   string
		faults []string
		err    error
		out    string
	}{
		{name: "served", out: "caddy: the host serves a certificate of *.box.example.org\n"},
		{name: "fault", faults: []string{"it ends soon"}, err: engine.ExitStatus{Code: 1}, out: "it ends soon\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := effecttest.NewMachine()
			m.Files["/etc/hostname"] = []byte("box\n")
			m.Files[hostVars] = []byte("WS_SLOT: 2\nWS_DOMAIN: example.org\n")
			m.Files[caddy.TokenPath] = []byte("sealed")
			var asked []string
			c := caddyCheck(enginecli.Env{Machine: m}, func(_ context.Context, zone string, server netip.AddrPort, _ time.Time, _ time.Duration) []string {
				asked = append(asked, zone+" at "+server.String())
				return tc.faults
			})
			var out strings.Builder
			c.SilenceUsage = true // as the root sets it
			c.SetArgs(nil)
			c.SetOut(&out)
			c.SetErr(io.Discard)
			if err := c.Execute(); !errors.Is(err, tc.err) || out.String() != tc.out {
				t.Errorf("check = %v, %q; want %v, %q", err, out.String(), tc.err, tc.out)
			}
			if got := strings.Join(asked, ", "); got != "box.example.org at 10.99.2.1:443" {
				t.Errorf("it asked %q, want box.example.org at 10.99.2.1:443 once", got)
			}
		})
	}
}
