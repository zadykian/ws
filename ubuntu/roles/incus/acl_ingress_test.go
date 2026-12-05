package incus

import (
	"context"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/slot"
	"github.com/zadykian/ws/ubuntu/values"
)

// ingressTunnel is the tunnel of the guest lab at 10.100.0.10, in slot s.
func ingressTunnel(s slot.Slot, forward ...string) values.GuestTunnel {
	return values.GuestTunnel{
		Guest: values.Guest{Name: "lab", Address: "10.100.0.10"}, Slot: s, ForwardFrom: forward,
		Peers: []values.TunnelPeer{{Name: "mac", Address: s.Mac().String()}, {Name: "ipad", Address: s.Server().Next().Next().String()}},
	}
}

func TestEachPeerGetsOneAllowToTheGuestsOwnAddresses(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[aclList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus network acl create ws-ingress"] = effecttest.Result{}
	changes, err := IngressACL(m, values.Incus{BridgeAddress: "10.100.0.1/24"}, []values.GuestTunnel{ingressTunnel(1)}).Plan(context.Background())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	body := m.Inputs[0]
	for _, want := range []string{"source: 10.99.1.2", "source: 10.99.1.3", "destination: 10.100.0.10,10.99.1.1"} {
		if !strings.Contains(body, want) {
			t.Errorf("the ACL lacks %q:\n%s", want, body)
		}
	}
	if n := strings.Count(body, "action: allow"); n != 2 || strings.Contains(body, "drop") {
		t.Errorf("the ACL has %d allows, want 2 and no drop (the bridge's default drops):\n%s", n, body)
	}
}

// A peer of WS_IKEWARD_FORWARD_FROM reaches its guest's addresses alone, as any peer: the host
// sends its packets to the VPN before the guest sees them.
func TestAForwardedPeerReachesItsGuestAlone(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[aclList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus network acl create ws-ingress"] = effecttest.Result{}
	tunnel := ingressTunnel(1, "10.99.1.2")
	changes, err := IngressACL(m, values.Incus{BridgeAddress: "10.100.0.1/24"}, []values.GuestTunnel{tunnel}).Plan(context.Background())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	body := m.Inputs[0]
	if n := strings.Count(body, "destination: 10.100.0.10,10.99.1.1\n"); n != 2 || !strings.Contains(body, "source: 10.99.1.2\n") {
		t.Errorf("the ACL gives %d of the 2 peers the guest's addresses alone:\n%s", n, body)
	}
}

func TestAnIngressACLWithNoGuestsHoldsNoRule(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[aclList] = effecttest.Result{Out: []byte(`[{"name":"ws-ingress","description":"` + ingressDescription + `","ingress":null,"egress":null,"config":{}}]`)}
	changes, err := IngressACL(m, values.Incus{BridgeAddress: "10.100.0.1/24"}, nil).Plan(context.Background())
	if err != nil || len(changes) != 0 {
		t.Errorf("changes = %v, err = %v, want none", changes, err)
	}
}

// A guest in the host's slot takes the tailnet's allow to both its addresses, and the host's allow to
// its ssh. A guest of no slot takes neither.
func TestAGuestInTheHostsSlotIsReachedByTheTailnetAndTheHostsSSH(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[aclList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus network acl create ws-ingress"] = effecttest.Result{}
	host := 2
	tunnel := ingressTunnel(1)
	tunnel.Guest = tunnel.Guest.WithHostSlot(&host)
	tunnel.Peers = nil
	changes, err := IngressACL(m, values.Incus{BridgeAddress: "10.100.0.1/24"}, []values.GuestTunnel{tunnel}).Plan(context.Background())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	body := m.Inputs[0]
	for _, want := range []string{"source: 100.64.0.0/10", "source: 10.100.0.1\n", "destination: 10.100.0.10,10.99.2.10\n", "protocol: tcp", "destination_port: \"22\""} {
		if !strings.Contains(body, want) {
			t.Errorf("the ACL lacks %q:\n%s", want, body)
		}
	}
	if n := strings.Count(body, "action: allow"); n != 2 {
		t.Errorf("the ACL has %d allows, want the tailnet's and the host's:\n%s", n, body)
	}
}

func TestAGuestOfNoHostSlotIsNotReachedByTheTailnet(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[aclList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus network acl create ws-ingress"] = effecttest.Result{}
	changes, err := IngressACL(m, values.Incus{BridgeAddress: "10.100.0.1/24"}, []values.GuestTunnel{ingressTunnel(2)}).Plan(context.Background())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(m.Inputs[0], "100.64.0.0/10") || strings.Contains(m.Inputs[0], "tcp") {
		t.Errorf("the ACL holds a tailnet or host rule with no slot:\n%s", m.Inputs[0])
	}
}
