package cli

import (
	"context"
	"errors"
	"io"
	"net"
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
	t.Parallel()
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

// runCaddyCheck runs ws ubuntu host caddy check on m, a host named box where m names none.
func runCaddyCheck(m *effecttest.Machine) (int, string, string) {
	if _, ok := m.Files["/etc/hostname"]; !ok {
		m.Files["/etc/hostname"] = []byte("box\n")
	}
	p := fakeProcess()
	p.Machine, p.Euid = m, 0
	return runWs(p, "", "ubuntu", "host", "caddy", "check")
}

// A user may read neither the values nor the token, so the check refuses one before it reads.
func TestCaddyCheckRefusesAnyoneButRoot(t *testing.T) {
	t.Parallel()
	p := fakeProcess()
	p.Machine, p.Euid = effecttest.NewMachine(), 1000
	if status, stdout, stderr := runWs(p, "", "ubuntu", "host", "caddy", "check"); status != 1 || stdout != "" || stderr != "ws ubuntu host caddy check: run it as root\n" {
		t.Errorf("status = %d, stdout %q, stderr %q; want a user refused", status, stdout, stderr)
	}
}

// The doctor stays green on a host that no run under the secrets has reached yet.
func TestCaddyCheckPassesWithNoTokenSealed(t *testing.T) {
	t.Parallel()
	status, stdout, stderr := runCaddyCheck(effecttest.NewMachine())
	if status != 0 || !strings.HasPrefix(stdout, "caddy: off, as no DNS token") || !strings.Contains(stdout, "on the Mac, ws macos servers enroll NAME brings it") {
		t.Errorf("status = %d, stdout %q, stderr %q; want Caddy said to be off", status, stdout, stderr)
	}
}

// A value that does not read is a fail of its own, never a check of the default's zone.
func TestCaddyCheckRefusesABadValue(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte("WS_DOMAIN: bad\n")
	if status, _, stderr := runCaddyCheck(m); status != 1 || !strings.Contains(stderr, "WS_DOMAIN") {
		t.Errorf("status = %d, stderr %q; want WS_DOMAIN refused", status, stderr)
	}
}

// The check names the zone by the host's name, so an empty one stops it before any request.
func TestCaddyCheckRefusesAnEmptyHostsName(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/etc/hostname"] = []byte("\n")
	if status, stdout, stderr := runCaddyCheck(m); status != 1 || stdout != "" || !strings.Contains(stderr, "/etc/hostname is empty") {
		t.Errorf("status = %d, stdout %q, stderr %q; want /etc/hostname named", status, stdout, stderr)
	}
}

// Once a token is sealed, the check asks Caddy on loopback for the zone under WS_DOMAIN, and the
// resolver for its record once the host is on a tailnet. A fault of either fails it.
func TestCaddyCheckAsksForTheZoneOnceATokenIsSealed(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		tailnet      string
		cert, record []string
		asked        string
		err          error
		out          string
	}{
		{name: "served", tailnet: `{"local":"100.64.0.7"}`, asked: "box.example.org at 127.0.0.1:444, box.example.org at 100.64.0.7",
			out: "caddy: the host serves a certificate of *.box.example.org, and its record gives 100.64.0.7\n"},
		{name: "no tailnet", record: []string{"never asked"}, asked: "box.example.org at 127.0.0.1:444",
			out: "caddy: the host serves a certificate of *.box.example.org, and has no record of it, as tailscale0 holds no IPv4 address\n"},
		{name: "faults", tailnet: `{"local":"100.64.0.7"}`, cert: []string{"it ends soon"}, record: []string{"no record"},
			asked: "box.example.org at 127.0.0.1:444, box.example.org at 100.64.0.7",
			err:   engine.ExitStatus{Code: 1}, out: "it ends soon\nno record\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := effecttest.NewMachine()
			m.Files["/etc/hostname"] = []byte("box\n")
			m.Files[hostVars] = []byte("WS_DOMAIN: example.org\n")
			m.Files[caddy.TokenPath] = []byte("sealed")
			m.Results["ip -j -4 address show"] = effecttest.Result{Out: []byte(`[{"ifname":"tailscale0","addr_info":[` + tc.tailnet + `]}]`)}
			var asked []string
			c := caddyCheck(enginecli.Env{Machine: m}, func(_ context.Context, zone string, server netip.AddrPort, _ time.Time, _ time.Duration) []string {
				asked = append(asked, zone+" at "+server.String())
				return tc.cert
			}, func(_ context.Context, _ *net.Resolver, zone string, at netip.Addr, _ time.Duration) []string {
				asked = append(asked, zone+" at "+at.String())
				return tc.record
			})
			var out strings.Builder
			c.SilenceUsage = true // as the root sets it
			c.SetArgs(nil)
			c.SetOut(&out)
			c.SetErr(io.Discard)
			if err := c.Execute(); !errors.Is(err, tc.err) || out.String() != tc.out {
				t.Errorf("check = %v, %q; want %v, %q", err, out.String(), tc.err, tc.out)
			}
			if got := strings.Join(asked, ", "); got != tc.asked {
				t.Errorf("it asked %q, want %q", got, tc.asked)
			}
		})
	}
}
