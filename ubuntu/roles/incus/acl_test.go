package incus

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	aclList = "incus network acl list --format json"
	// hostAddrs is the read of the host's addresses, and privateAddrs its answer on a host whose
	// one global address is private, as a LAN's or a runner's.
	hostAddrs    = "ip -j -4 address show scope global"
	privateAddrs = `[{"ifindex":2,"ifname":"eth0","addr_info":[{"family":"inet","local":"10.1.0.4","prefixlen":16,"scope":"global"}]}]`
)

// aclMachine is a machine whose ip answers addrs.
func aclMachine(addrs string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results[hostAddrs] = effecttest.Result{Out: []byte(addrs)}
	return m
}

// created plans the ACL on a machine that lacks it, applies the create, and returns its YAML.
func created(t *testing.T, addrs string) string {
	m := aclMachine(addrs)
	m.Results[aclList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus network acl create ws-egress"] = effecttest.Result{}
	changes, err := EgressACL(m, nil).Plan(context.Background())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	return m.Inputs[0]
}

// existing is incus's list of the ACL with its rules, the drop's destination being dropped.
func existing(dropped string) []byte {
	return []byte(`[{"name":"ws-egress","description":"` + aclDescription + `","used_by":["/1.0/networks/incusbr0"],
"ingress":null,"egress":[{"action":"drop","state":"enabled","destination":"` + dropped + `","description":"` + dropDescription + `"},
{"action":"allow","state":"enabled","destination":"0.0.0.0/0","description":"` + allowDescription + `"}],"config":{}}]`)
}

func TestAMissingEgressACLDropsThePrivateRangesAndAllowsTheRest(t *testing.T) {
	t.Parallel()
	body := created(t, privateAddrs)
	// The private, link-local, multicast and broadcast ranges, and Azure's platform address.
	for _, r := range []string{"10.0.0.0/8", "100.64.0.0/10", "169.254.0.0/16", "172.16.0.0/12", "192.168.0.0/16", "224.0.0.0/4", "255.255.255.255/32", "168.63.129.16/32"} {
		if !strings.Contains(body, r) {
			t.Errorf("the ACL lacks %s:\n%s", r, body)
		}
	}
	drop, allow := strings.Index(body, "action: drop"), strings.Index(body, "action: allow")
	if drop < 0 || allow < 0 || strings.Contains(body, "ingress") {
		t.Errorf("the ACL has a drop and an allow, and no ingress, which ws-ingress holds:\n%s", body)
	}
	if strings.Contains(body, "10.1.0.4") {
		t.Errorf("a private address of the host's is dropped by its range, not by itself:\n%s", body)
	}
}

// A cloud VM's public address lies in no private range, so the drop names it.
func TestAPublicAddressOfTheHostsIsDropped(t *testing.T) {
	t.Parallel()
	body := created(t, `[{"ifindex":2,"ifname":"ens3","addr_info":[{"family":"inet","local":"203.0.113.5","prefixlen":24,"broadcast":"203.0.113.255","scope":"global","dynamic":true}]},
{"ifindex":3,"ifname":"incusbr0","addr_info":[{"family":"inet","local":"10.99.0.1","prefixlen":24,"scope":"global"}]},
{"ifindex":4,"ifname":"ens4","addr_info":[{"family":"inet","local":"198.51.100.7","prefixlen":32,"scope":"global"},{"family":"inet","local":"203.0.113.5","prefixlen":24,"scope":"global"}]}]`)
	want := strings.Join(append(append(slices.Clone(values.PrivateRanges), values.PlatformAddresses...), "198.51.100.7/32", "203.0.113.5/32"), ",")
	if !strings.Contains(body, "destination: "+want+"\n") {
		t.Errorf("the drop is not the ranges, the platform's and the host's two, once each and in order:\n%s", body)
	}
}

// ip prints `{}` for each address that its scope filter drops from a link that keeps a global one,
// as a link-local address beside DHCP's.
func TestAnEmptyAddressEntryOfALinkIsSkipped(t *testing.T) {
	t.Parallel()
	body := created(t, `[{"ifindex":2,"ifname":"ens3","addr_info":[{},{"family":"inet","local":"203.0.113.5","prefixlen":24,"scope":"global"}]}]`)
	want := strings.Join(append(append(slices.Clone(values.PrivateRanges), values.PlatformAddresses...), "203.0.113.5/32"), ",")
	if !strings.Contains(body, "destination: "+want+"\n") {
		t.Errorf("the drop is not the ranges, the platform's and the host's one:\n%s", body)
	}
}

// An allow with no destination accepts a frame of any ether type. One in a VLAN tag then passes with
// a source that no filter reads, so a held ACL with such an allow is edited.
func TestTheEgressACLAllowsIPv4Alone(t *testing.T) {
	t.Parallel()
	if body := created(t, privateAddrs); !strings.Contains(body, "destination: 0.0.0.0/0\n") {
		t.Errorf("the allow names no IPv4 destination:\n%s", body)
	}
	dropped := strings.Join(append(slices.Clone(values.PrivateRanges), values.PlatformAddresses...), ",")
	m := aclMachine(privateAddrs)
	m.Results[aclList] = effecttest.Result{Out: bytes.Replace(existing(dropped), []byte(`"destination":"0.0.0.0/0",`), nil, 1)}
	changes, err := EgressACL(m, nil).Plan(t.Context())
	if err != nil || len(changes) != 1 || !strings.HasPrefix(changes[0].String(), "edit the network ACL ws-egress: egress") {
		t.Errorf("changes = %v, err = %v, want an edit of the egress rules", changes, err)
	}
}

func TestAnEgressACLWithItsRulesIsLeftAlone(t *testing.T) {
	t.Parallel()
	m := aclMachine(privateAddrs)
	m.Results[aclList] = effecttest.Result{Out: existing(strings.Join(append(slices.Clone(values.PrivateRanges), values.PlatformAddresses...), ","))}
	changes, err := EgressACL(m, nil).Plan(context.Background())
	if err != nil || len(changes) != 0 {
		t.Errorf("changes = %v, err = %v, want none", changes, err)
	}
}

// A host whose public address moved, as a VM's after a stop, edits the drop.
func TestAnEgressACLOfAnotherAddressIsEdited(t *testing.T) {
	t.Parallel()
	m := aclMachine(`[{"ifname":"ens3","addr_info":[{"family":"inet","local":"203.0.113.6","prefixlen":24,"scope":"global"}]}]`)
	m.Results[aclList] = effecttest.Result{Out: existing(strings.Join(append(slices.Clone(values.PrivateRanges), values.PlatformAddresses[0], "203.0.113.5/32"), ","))}
	changes, err := EgressACL(m, nil).Plan(context.Background())
	if err != nil || len(changes) != 1 || !strings.Contains(changes[0].String(), "203.0.113.6/32") {
		t.Errorf("changes = %v, err = %v, want an edit to the new address", changes, err)
	}
}

func TestAnEgressACLFailsWhereTheHostsAddressesAreUnread(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[hostAddrs] = effecttest.Result{Err: errors.New("exit status 1")}
	if _, err := EgressACL(m, nil).Plan(context.Background()); err == nil || !strings.Contains(err.Error(), "ip -j -4 address show") {
		t.Errorf("err = %v, want one that names the read", err)
	}
	m.Results[hostAddrs] = effecttest.Result{Out: []byte(`[{"ifname":"ens3","addr_info":[{"local":"not an address"}]}]`)}
	if _, err := EgressACL(m, nil).Plan(context.Background()); err == nil || !strings.Contains(err.Error(), "not an address") {
		t.Errorf("err = %v, want one that names the bad address", err)
	}
}

func TestAnEgressACLWithAnAllowedRangeIsEdited(t *testing.T) {
	t.Parallel()
	m := aclMachine(privateAddrs)
	m.Results[aclList] = effecttest.Result{Out: []byte(`[{"name":"ws-egress","egress":[{"action":"allow","state":"enabled"}]}]`)}
	changes, err := EgressACL(m, nil).Plan(context.Background())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "edit the network ACL ws-egress: description, egress" {
		t.Errorf("first line = %q", head)
	}
}
