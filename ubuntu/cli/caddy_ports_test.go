package cli

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	portsFile    = "/usr/local/lib/ws/caddy/ports.nft"
	portsService = "ws-caddy-ports.service"
	portsTable   = "chain of ports\n"
	// portsInForce and portsLoads are the commands of service/caddy-ports's drift, as the fake keys
	// them.
	portsInForce = "nft list table ip ws_caddy"
	portsLoads   = `unshare --net sh -c nft -f "$1" && nft list table ip ws_caddy sh ` + portsFile
)

// portsHost is a host whose Caddy is off, as no token is sealed, with its units and its systemd.
// Its nft takes the new table, and none is in force yet.
func portsHost(t *testing.T) (*effecttest.Machine, *effecttest.Units, []kind.Unit) {
	t.Helper()
	m, u := caddyMachine("box"), &effecttest.Units{}
	delete(m.Files, caddySealed)
	m.Results["/usr/sbin/nft -c -f "+portsFile+".ws-check"] = effecttest.Result{}
	m.Results[portsInForce] = effecttest.Result{Err: errors.New("no such table")}
	m.Results[portsLoads] = effecttest.Result{Out: []byte(portsTable)}
	h, err := values.LoadHost(m, hostVars)
	if err != nil {
		t.Fatal(err)
	}
	return m, u, loadSpecs(t, kind.Env{M: m, U: u, Out: &effecttest.Out{}, Data: h, Side: "host", Self: selfPath})
}

// The table loads while Caddy is off, starts Caddy by nothing, and stays put on a second run.
func TestCaddyPortsLoadWithNoToken(t *testing.T) {
	t.Parallel()
	m, u, units := portsHost(t)
	applyUnit(t, units, "service/caddy-ports")
	if s := u.States[portsService]; !s.Active || !s.Enabled {
		t.Errorf("%s is %+v, want it on now and at each boot", portsService, s)
	}
	if calls := strings.Join(u.Calls, ", "); strings.Contains(calls, "caddy.service") {
		t.Errorf("unit calls %q, want none of Caddy's", calls)
	}
	m.Results[portsInForce] = effecttest.Result{Out: []byte(portsTable)}
	if got := applyUnit(t, units, "service/caddy-ports"); got != nil {
		t.Errorf("second plan %q, want none", got)
	}
}

// A table that a hand changed or flushed loads again, with no moment between a stop and a start.
func TestCaddyPortsReloadWhereTheTableInForceDiffers(t *testing.T) {
	t.Parallel()
	for name, inForce := range map[string]effecttest.Result{
		"changed": {Out: []byte("chain changed by hand\n")}, "gone": {Err: errors.New("no such table")},
	} {
		m, u, units := portsHost(t)
		applyUnit(t, units, "service/caddy-ports")
		m.Results[portsInForce], u.Calls = inForce, nil
		applyUnit(t, units, "service/caddy-ports")
		if want := []string{"reload " + portsService}; !reflect.DeepEqual(u.Calls, want) {
			t.Errorf("the table %s: unit calls %q, want %q", name, u.Calls, want)
		}
	}
}

// Each boot loads the table ahead of the network, so no device finds a port of the host's before its
// redirect. A reload loads the file again, as reload in the unit's spec needs.
func TestCaddyPortsServiceLoadsTheTableAheadOfTheNetwork(t *testing.T) {
	t.Parallel()
	m, _, units := portsHost(t)
	applyUnit(t, units, "service/caddy-ports")
	lines := strings.Split(string(m.Files["/etc/systemd/system/"+portsService]), "\n")
	for _, want := range []string{
		"WantedBy=sysinit.target", "Before=network-pre.target shutdown.target", "Wants=network-pre.target",
		"ExecStart=/usr/sbin/nft -f " + portsFile, "ExecReload=/usr/sbin/nft -f " + portsFile,
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("the unit lacks the line %q", want)
		}
	}
}

// What the tailnet opens on the host at 443 and from port 1024 up goes to Caddy's 444, ahead of a
// port that Docker publishes. The other ports below stay the host's, as sshd's, and a routed packet
// is not the host's.
func TestCaddyPortsTakeTheTailnetsAlone(t *testing.T) {
	t.Parallel()
	m, _, units := portsHost(t)
	applyUnit(t, units, "service/caddy-ports")
	var rules []string
	for _, line := range strings.Split(string(m.Files[portsFile]), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			rules = append(rules, line)
		}
	}
	want := []string{
		"destroy table ip ws_caddy", "table ip ws_caddy {", "chain ports {",
		"type nat hook prerouting priority dstnat - 1; policy accept;",
		`iifname "tailscale0" fib daddr type local tcp dport { 443, 1024-65535 } redirect to :444`, "}", "}",
	}
	if !reflect.DeepEqual(rules, want) {
		t.Errorf("the table is %q, want %q", rules, want)
	}
}
