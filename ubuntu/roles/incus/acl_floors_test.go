package incus

import (
	"context"
	"net/netip"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// vpnDrop plans ws-egress for floors on a machine that lacks it, and returns its drop's
// destination.
func vpnDrop(t *testing.T, addrs string, floors ...string) string {
	m := aclMachine(addrs)
	m.Results[aclList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus network acl create ws-egress"] = effecttest.Result{}
	var prefixes []netip.Prefix
	for _, f := range floors {
		prefixes = append(prefixes, netip.MustParsePrefix(f))
	}
	changes, err := EgressACL(m, prefixes).Plan(context.Background())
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

// On a host with floors, Incus applies each drop before any allow, so the drop names the private
// ranges less the floor.
func TestTheACLDropsThePrivateRangesLessAFloor(t *testing.T) {
	t.Parallel()
	got := vpnDrop(t, privateAddrs, "10.20.0.0/16")
	want := "10.0.0.0/12,10.16.0.0/14,10.21.0.0/16,10.22.0.0/15,10.24.0.0/13,10.32.0.0/11,10.64.0.0/10,10.128.0.0/9," +
		"100.64.0.0/10,169.254.0.0/16,172.16.0.0/12,192.168.0.0/16,224.0.0.0/4,255.255.255.255/32,168.63.129.16/32"
	if got != want {
		t.Errorf("drop = %s\nwant   %s", got, want)
	}
}

// A floor that is a private range whole takes the range out of the drop. The host's own address in
// a floor stays dropped.
func TestTheACLLeavesOutAWholeRangeAndKeepsTheHostsAddress(t *testing.T) {
	t.Parallel()
	got := vpnDrop(t, `[{"ifname":"eth0","addr_info":[{"local":"172.20.0.4"}]}]`, "172.16.0.0/12")
	if strings.Contains(got, "172.16.0.0") || !strings.Contains(got, "10.0.0.0/8,100.64.0.0/10,169.254.0.0/16,192.168.0.0/16") ||
		!strings.HasSuffix(got, ",172.20.0.4/32") {
		t.Errorf("drop = %s, want 172.16.0.0/12 out and the host's 172.20.0.4 in", got)
	}
}

// The tunnel's address on ikeward0 comes and goes with the tunnel, so the drop leaves it out: a
// second setup after the tunnel is up changes nothing.
func TestTheACLLeavesOutTheTunnelsAddress(t *testing.T) {
	t.Parallel()
	down := vpnDrop(t, privateAddrs, "10.20.0.0/16")
	up := vpnDrop(t, `[{"ifname":"eth0","addr_info":[{"local":"10.1.0.4"}]},`+
		`{"ifname":"ikeward0","addr_info":[{"local":"10.20.5.7"}]}]`, "10.20.0.0/16")
	if up != down || strings.Contains(up, "10.20.5.7") {
		t.Errorf("drop with the tunnel up = %s\nwant the drop with it down: %s", up, down)
	}
}

// Every guest's NIC takes ws-egress, with both defaults at drop. A fork takes its root guest's.
func TestEveryGuestsNICTakesTheOneEgressACL(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"---\n", "WS_NVIDIA_GPU: true\n"} {
		nic := nicDevice(nicKeys(resolvedWith(t, lab, text).WithHostSlot(1)))
		if nic["security.acls"] != "ws-egress,ws-ingress" || nic["security.acls.default.egress.action"] != "drop" ||
			nic["security.acls.default.ingress.action"] != "drop" {
			t.Errorf("%q: NIC = %v, want the ACLs ws-egress,ws-ingress and both defaults at drop", text, nic)
		}
	}
}

// The ACL says what it lets through: the VPN's floors where the host has them.
func TestTheACLsDescriptionNamesTheFloors(t *testing.T) {
	t.Parallel()
	for floors, want := range map[int]string{0: aclDescription, 1: vpnACLDescription} {
		var prefixes []netip.Prefix
		if floors > 0 {
			prefixes = append(prefixes, netip.MustParsePrefix("10.20.0.0/16"))
		}
		if got := EgressACL(aclMachine(privateAddrs), prefixes).(egressACL).description; got != want {
			t.Errorf("with %d floors, description = %q, want %q", floors, got, want)
		}
	}
}
