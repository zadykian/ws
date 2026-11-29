package tunnel

import (
	"net/netip"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

// throwFloor is a throw of the floor 10.20.0.0/16 in lab's table, as ip -j prints it.
const throwFloor = `{"type":"throw","dst":"10.20.0.0/16","table":"1001","flags":[]}`

var floors = []netip.Prefix{netip.MustParsePrefix("10.20.0.0/16"), netip.MustParsePrefix("198.51.100.0/24")}

// forwarding is lab's tunnel with mac listed in WS_IKEWARD_FORWARD_FROM.
func forwarding() values.GuestTunnel {
	t := labGuestTunnel()
	t.ForwardFrom = []string{"10.99.1.2"}
	return t
}

func throwPlan(t *testing.T, routes string, tunnel values.GuestTunnel, f []netip.Prefix) []string {
	m := forwardMachine("["+labRule+"]", "["+labGateway+","+labFloor+routes+"]")
	return headlines(t, Forward{M: m, Tunnels: []values.GuestTunnel{tunnel}, Bridge: "incusbr0", Floors: f})
}

// A throw of each floor sends a listed peer's packet on to ikeward's rules. They route it out
// ikeward0, or fail with no route while the VPN is down.
func TestAGuestThatForwardsGetsAThrowOfEachFloor(t *testing.T) {
	got := throwPlan(t, "", forwarding(), floors)
	want := []string{
		"throw 10.20.0.0/16 out of table 1001, so that lab's forwarded peers reach the VPN",
		"throw 198.51.100.0/24 out of table 1001, so that lab's forwarded peers reach the VPN",
	}
	if !slices.Equal(got, want) {
		t.Errorf("plan = %q, want %q", got, want)
	}
	if got := throwPlan(t, ","+throwFloor, forwarding(), floors[:1]); len(got) != 0 {
		t.Errorf("plan = %q, want none: the throw is there", got)
	}
}

// ip prints the throw of a /32 floor as the address alone, so a second run finds it there.
func TestTheThrowOfAHostFloorIsFoundAsIpPrintsIt(t *testing.T) {
	host := []netip.Prefix{netip.MustParsePrefix("10.20.0.5/32")}
	if got := throwPlan(t, `,{"type":"throw","dst":"10.20.0.5","table":"1001","flags":[]}`, forwarding(), host); len(got) != 0 {
		t.Errorf("plan = %q, want none: the throw is there", got)
	}
}

// A throw that no floor or listed peer wants goes: the list emptied, the floor went, or the switch
// moved to a guest of another slot.
func TestAThrowNoTunnelWantsIsDeleted(t *testing.T) {
	stale := "delete the throw of 10.20.0.0/16 in table 1001, which no guest's tunnel wants"
	for name, tc := range map[string]struct {
		tunnel values.GuestTunnel
		floors []netip.Prefix
	}{
		"the list emptied": {labGuestTunnel(), floors},
		"the floor went":   {forwarding(), floors[1:]},
		"no profile":       {forwarding(), nil},
	} {
		got := throwPlan(t, ","+throwFloor, tc.tunnel, tc.floors)
		if !slices.Contains(got, stale) {
			t.Errorf("%s: plan = %q, want %q", name, got, stale)
		}
	}
	m := forwardMachine("["+labRule+"]", "["+labGateway+","+labFloor+`,{"type":"throw","dst":"10.20.0.0/16","table":"1007","flags":[]}]`)
	got := headlines(t, Forward{M: m, Tunnels: []values.GuestTunnel{forwarding()}, Bridge: "incusbr0", Floors: floors[:1]})
	want := []string{
		"throw 10.20.0.0/16 out of table 1001, so that lab's forwarded peers reach the VPN",
		"delete the throw of 10.20.0.0/16 in table 1007, which no guest's tunnel wants",
	}
	if !slices.Equal(got, want) {
		t.Errorf("switch moved: plan = %q, want %q", got, want)
	}
}

// A throw of a table outside the slots' is no tunnel's, as ikeward's own table 220.
func TestAThrowOfAnotherTableStays(t *testing.T) {
	if got := throwPlan(t, `,{"type":"throw","dst":"10.20.0.0/16","table":"220","flags":[]}`, labGuestTunnel(), nil); len(got) != 0 {
		t.Errorf("plan = %q, want none", got)
	}
}

func TestTheThrowsAreAppliedAsIpTakesThem(t *testing.T) {
	m := forwardMachine("["+labRule+"]", "["+labGateway+","+labFloor+`,{"type":"throw","dst":"10.30.0.0/16","table":"1001","flags":[]}]`)
	m.Results["ip -4 route replace throw 10.20.0.0/16 table 1001"] = effecttest.Result{}
	m.Results["ip -4 route delete throw 10.30.0.0/16 table 1001"] = effecttest.Result{}
	cs, err := Forward{M: m, Tunnels: []values.GuestTunnel{forwarding()}, Bridge: "incusbr0", Floors: floors[:1]}.Plan(t.Context())
	if err != nil || len(cs) != 2 {
		t.Fatalf("plan = %v, %v", cs, err)
	}
	for _, c := range cs {
		if err := c.Apply(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}
