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

	"github.com/spf13/cobra"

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

// eachCaddyCheck runs a test for each check of Caddy's, by the name of its command.
func eachCaddyCheck(t *testing.T, test func(t *testing.T, name string)) {
	t.Helper()
	for _, name := range []string{"certificate", "record"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test(t, name)
		})
	}
}

// runCaddyCheck runs ws ubuntu host caddy's check of that name on m, a host named box where m names
// none.
func runCaddyCheck(m *effecttest.Machine, name string) (int, string, string) {
	if _, ok := m.Files["/etc/hostname"]; !ok {
		m.Files["/etc/hostname"] = []byte("box\n")
	}
	p := fakeProcess()
	p.Machine, p.Euid = m, 0
	return runWs(p, "", "ubuntu", "host", "caddy", name)
}

// A user may read neither the values nor the token, so each check refuses one before it reads.
func TestCaddyChecksRefuseAnyoneButRoot(t *testing.T) {
	t.Parallel()
	eachCaddyCheck(t, func(t *testing.T, name string) {
		p := fakeProcess()
		p.Machine, p.Euid = effecttest.NewMachine(), 1000
		if status, stdout, stderr := runWs(p, "", "ubuntu", "host", "caddy", name); status != 1 || stdout != "" || stderr != "ws ubuntu host caddy "+name+": run it as root\n" {
			t.Errorf("status = %d, stdout %q, stderr %q; want a user refused", status, stdout, stderr)
		}
	})
}

// The doctor stays green on a host that no run under the secrets has reached yet.
func TestCaddyChecksPassWithNoTokenSealed(t *testing.T) {
	t.Parallel()
	eachCaddyCheck(t, func(t *testing.T, name string) {
		status, stdout, stderr := runCaddyCheck(effecttest.NewMachine(), name)
		if status != 0 || !strings.HasPrefix(stdout, "caddy: off, as no DNS token") || !strings.Contains(stdout, "on the Mac, ws macos servers enroll NAME brings it") {
			t.Errorf("status = %d, stdout %q, stderr %q; want Caddy said to be off", status, stdout, stderr)
		}
	})
}

// A value that does not read is a fail of its own, never a check of the default's zone.
func TestCaddyChecksRefuseABadValue(t *testing.T) {
	t.Parallel()
	eachCaddyCheck(t, func(t *testing.T, name string) {
		m := effecttest.NewMachine()
		m.Files[hostVars] = []byte("WS_DOMAIN: bad\n")
		if status, _, stderr := runCaddyCheck(m, name); status != 1 || !strings.Contains(stderr, "WS_DOMAIN") {
			t.Errorf("status = %d, stderr %q; want WS_DOMAIN refused", status, stderr)
		}
	})
}

// Each check names the zone by the host's name, so an empty one stops it before any request.
func TestCaddyChecksRefuseAnEmptyHostsName(t *testing.T) {
	t.Parallel()
	eachCaddyCheck(t, func(t *testing.T, name string) {
		m := effecttest.NewMachine()
		m.Files["/etc/hostname"] = []byte("\n")
		if status, stdout, stderr := runCaddyCheck(m, name); status != 1 || stdout != "" || !strings.Contains(stderr, "/etc/hostname is empty") {
			t.Errorf("status = %d, stdout %q, stderr %q; want /etc/hostname named", status, stdout, stderr)
		}
	})
}

// sealedHost returns a host named box under example.org, with a token sealed.
func sealedHost() *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Files["/etc/hostname"] = []byte("box\n")
	m.Files[hostVars] = []byte("WS_DOMAIN: example.org\n")
	m.Files[caddy.TokenPath] = []byte("sealed")
	return m
}

// executeCheck runs the command c alone, and returns what it prints.
func executeCheck(c *cobra.Command) (string, error) {
	var out strings.Builder
	c.SilenceUsage = true // as the root sets it
	c.SetArgs(nil)
	c.SetOut(&out)
	c.SetErr(io.Discard)
	err := c.Execute()
	return out.String(), err
}

// Once a token is sealed, the check asks Caddy on loopback for the zone under WS_DOMAIN. The
// machine answers no ip command, so a check that read the tailnet's address would err.
func TestCaddyCertificateAsksCaddyForTheZone(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		problems []string
		err      error
		out      string
	}{
		{name: "served", out: "caddy: the host serves a certificate of *.box.example.org\n"},
		{name: "faults", problems: []string{"it ends soon", "a wrong name"}, err: engine.ExitStatus{Code: 1}, out: "it ends soon\na wrong name\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var asked []string
			out, err := executeCheck(caddyCertificate(enginecli.Env{Machine: sealedHost()},
				func(_ context.Context, zone string, server netip.AddrPort, _ time.Time, _ time.Duration) []string {
					asked = append(asked, zone+" at "+server.String())
					return tc.problems
				}))
			if !errors.Is(err, tc.err) || out != tc.out {
				t.Errorf("certificate = %v, %q; want %v, %q", err, out, tc.err, tc.out)
			}
			if got, want := strings.Join(asked, ", "), "box.example.org at 127.0.0.1:444"; got != want {
				t.Errorf("it asked %q, want %q", got, want)
			}
		})
	}
}

// Once a token is sealed, the check asks the resolver for the zone's record, but only where the host
// is on a tailnet, as Caddy writes none without.
func TestCaddyRecordAsksTheResolverOnATailnet(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		tailnet  string
		problems []string
		asked    string
		err      error
		out      string
	}{
		{name: "right", tailnet: `{"local":"100.64.0.7"}`, asked: "box.example.org at 100.64.0.7",
			out: "caddy: the record of *.box.example.org gives 100.64.0.7\n"},
		{name: "no tailnet", problems: []string{"never asked"},
			out: "caddy: the host has no record of *.box.example.org, as tailscale0 holds no IPv4 address\n"},
		{name: "fault", tailnet: `{"local":"100.64.0.7"}`, problems: []string{"no record"}, asked: "box.example.org at 100.64.0.7",
			err: engine.ExitStatus{Code: 1}, out: "no record\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := sealedHost()
			m.Results["ip -j -4 address show"] = effecttest.Result{Out: []byte(`[{"ifname":"tailscale0","addr_info":[` + tc.tailnet + `]}]`)}
			var asked []string
			out, err := executeCheck(caddyRecord(enginecli.Env{Machine: m},
				func(_ context.Context, _ *net.Resolver, zone string, at netip.Addr, _ time.Duration) []string {
					asked = append(asked, zone+" at "+at.String())
					return tc.problems
				}))
			if !errors.Is(err, tc.err) || out != tc.out {
				t.Errorf("record = %v, %q; want %v, %q", err, out, tc.err, tc.out)
			}
			if got := strings.Join(asked, ", "); got != tc.asked {
				t.Errorf("it asked %q, want %q", got, tc.asked)
			}
		})
	}
}
