package cli

import (
	"errors"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The forward reads the floors from the host's values, so a listed peer's table throws each.
func TestTheForwardThrowsTheHostsFloors(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte("WS_INCUS_GUESTS:\n  - {name: lab, address: 10.100.0.10, cpu: 4, memory: 8GiB, disk: 200GiB, docker: 100GiB}\n" +
		"WS_IKEWARD_PROFILE: /root/vpn/c\nWS_IKEWARD_DNS: 10.20.0.53\nWS_IKEWARD_DOMAINS: [example.internal]\nWS_IKEWARD_FLOORS: [10.20.0.0/16]\n")
	m.Files["/etc/ws/guests/lab/values.yml"] = []byte("WS_TUNNEL_ADDRESS: 10.99.1.1/24\nWS_TUNNEL_PORT: 51821\nWS_PRIVATE_NETWORK: true\n" +
		"WS_TUNNEL_PEERS: [{name: mac, address: 10.99.1.2}]\nWS_IKEWARD_FORWARD_FROM: [10.99.1.2]\n")
	m.Results["ip -j -4 rule show"] = effecttest.Result{Out: []byte(`[{"priority":1001,"iif":"wg1","table":"1001"}]`)}
	m.Results["ip -j -4 route show table all"] = effecttest.Result{Out: []byte(`[` +
		`{"dst":"default","gateway":"10.100.0.10","dev":"incusbr0","table":"1001"},` +
		`{"type":"unreachable","dst":"default","table":"1001","metric":4294967295}]`)}
	c := newTunnelGuestsCmd(enginecli.Env{Machine: m}, nil)
	var out strings.Builder
	c.SetOut(&out)
	c.SetErr(&out)
	c.SetArgs([]string{"forward", "--check"})
	if err := c.Execute(); !errors.Is(err, enginecli.ErrDue) {
		t.Fatalf("forward --check = %v, want the throw due", err)
	}
	if want := "throw 10.20.0.0/16 out of table 1001"; !strings.Contains(out.String(), want) {
		t.Errorf("forward --check printed %q, want %q", out.String(), want)
	}
}
