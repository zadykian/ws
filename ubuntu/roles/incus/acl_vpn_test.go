package incus

import (
	"context"
	"net/netip"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// vpnDrop plans ws-egress-vpn for floors on a machine that lacks it, and returns its drop's
// destination.
func vpnDrop(t *testing.T, addrs string, floors ...string) string {
	m := aclMachine(addrs)
	m.Results[aclList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus network acl create ws-egress-vpn"] = effecttest.Result{}
	var prefixes []netip.Prefix
	for _, f := range floors {
		prefixes = append(prefixes, netip.MustParsePrefix(f))
	}
	changes, err := VPNEgressACL(m, prefixes).Plan(context.Background())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, dest, _ := strings.Cut(m.Inputs[0], "destination: ")
	dest, _, _ = strings.Cut(dest, "\n")
	return dest
}

// Incus applies each drop before any allow, so the drop names the private ranges less the floor.
func TestTheVPNsACLDropsThePrivateRangesLessAFloor(t *testing.T) {
	got := vpnDrop(t, privateAddrs, "10.20.0.0/16")
	want := "10.0.0.0/12,10.16.0.0/14,10.21.0.0/16,10.22.0.0/15,10.24.0.0/13,10.32.0.0/11,10.64.0.0/10,10.128.0.0/9," +
		"100.64.0.0/10,169.254.0.0/16,172.16.0.0/12,192.168.0.0/16,224.0.0.0/4,255.255.255.255/32,168.63.129.16/32"
	if got != want {
		t.Errorf("drop = %s\nwant   %s", got, want)
	}
}

// A floor that is a private range whole takes the range out of the drop. The host's own address in
// a floor stays dropped.
func TestTheVPNsACLLeavesOutAWholeRangeAndKeepsTheHostsAddress(t *testing.T) {
	got := vpnDrop(t, `[{"ifname":"eth0","addr_info":[{"local":"172.20.0.4"}]}]`, "172.16.0.0/12")
	if strings.Contains(got, "172.16.0.0") || !strings.Contains(got, "10.0.0.0/8,100.64.0.0/10,169.254.0.0/16,192.168.0.0/16") ||
		!strings.HasSuffix(got, ",172.20.0.4/32") {
		t.Errorf("drop = %s, want 172.16.0.0/12 out and the host's 172.20.0.4 in", got)
	}
}

// The guest of WS_PRIVATE_NETWORK takes ws-egress-vpn on its NIC, any other ws-egress, and each
// both defaults at drop.
func TestTheNICOfTheVPNsGuestTakesItsACL(t *testing.T) {
	for text, want := range map[string]string{
		"WS_TUNNEL_ADDRESS: 10.99.1.1/24\n":                           "ws-egress,ws-ingress",
		"WS_TUNNEL_ADDRESS: 10.99.1.1/24\nWS_PRIVATE_NETWORK: true\n": "ws-egress-vpn,ws-ingress",
	} {
		tunnel, err := resolvedWith(t, lab, text).Resolved()
		if err != nil {
			t.Fatal(err)
		}
		nic := nicDevice(nicKeys(tunnel))
		if nic["security.acls"] != want || nic["security.acls.default.egress.action"] != "drop" ||
			nic["security.acls.default.ingress.action"] != "drop" {
			t.Errorf("%q: NIC = %v, want the ACLs %s and both defaults at drop", text, nic, want)
		}
	}
}
