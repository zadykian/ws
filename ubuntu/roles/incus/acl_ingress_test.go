package incus

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/slot"
	"github.com/zadykian/ws/ubuntu/values"
)

// ingressBody plans IngressACL for the guests of in against no ACL, applies the create, and returns
// the ACL's body.
func ingressBody(t *testing.T, in values.Incus) string {
	t.Helper()
	m := effecttest.NewMachine()
	m.Results[aclList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus network acl create ws-ingress"] = effecttest.Result{}
	changes, err := IngressACL(m, in).Plan(context.Background())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	return m.Inputs[0]
}

// inSlot is the guest name at the bridge's address 10.100.0.last, in the host's slot s.
func inSlot(name string, last int, s slot.Slot) values.Guest {
	return values.Guest{Name: name, Address: fmt.Sprintf("10.100.0.%d", last)}.WithHostSlot(s)
}

// The slot address reaches the bridge's subnet on every port, as Caddy dials a guest's server from
// it. The rule names no guest, so a fork takes it too, and it stands with no guest.
func TestTheSlotAddressReachesEveryPortOfTheBridgesSubnet(t *testing.T) {
	t.Parallel()
	body := ingressBody(t, values.Incus{BridgeAddress: "10.100.0.1/24", Slot: 2})
	want := "    - action: allow\n      description: " + slotDescription + "\n      destination: 10.100.0.0/24\n" +
		"      source: 10.99.2.1\n      state: enabled\n"
	if !strings.Contains(body, want) || strings.Count(body, "action: allow") != 1 {
		t.Errorf("the ACL lacks the slot address's rule alone, with no protocol or port:\n%s", body)
	}
}

// A guest in the host's slot takes the tailnet's allow to both its addresses, and the host's allow
// to its ssh.
func TestAGuestInTheHostsSlotIsReachedByTheTailnetAndTheHostsSSH(t *testing.T) {
	t.Parallel()
	body := ingressBody(t, values.Incus{BridgeAddress: "10.100.0.1/24", Guests: []values.Guest{inSlot("lab", 10, 2)}})
	for _, want := range []string{"source: 100.64.0.0/10", "source: 10.100.0.1\n", "destination: 10.100.0.10,10.99.2.10\n", "protocol: tcp", "destination_port: \"22\""} {
		if !strings.Contains(body, want) {
			t.Errorf("the ACL lacks %q:\n%s", want, body)
		}
	}
	if n := strings.Count(body, "action: allow"); n != 3 || strings.Contains(body, "drop") {
		t.Errorf("the ACL has %d allows, want the tailnet's, the host's two, and no drop:\n%s", n, body)
	}
}

// The tailnet's range is the one source but the host's two addresses: no allow names a peer's.
func TestTheIngressACLNamesNoPeer(t *testing.T) {
	t.Parallel()
	body := ingressBody(t, values.Incus{BridgeAddress: "10.100.0.1/24", Guests: []values.Guest{inSlot("lab", 10, 2), inSlot("other", 11, 2)}})
	if n := strings.Count(body, "action: allow"); n != 5 {
		t.Errorf("the ACL has %d allows, want 2 a guest and the slot address's:\n%s", n, body)
	}
	for _, line := range strings.Split(body, "\n") {
		if source, ok := strings.CutPrefix(strings.TrimSpace(line), "source: "); ok && source != "100.64.0.0/10" && source != "10.100.0.1" && source != "10.99.0.1" {
			t.Errorf("the ACL has a source %s, want the tailnet's range and the host's addresses:\n%s", source, body)
		}
	}
}
