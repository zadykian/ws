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

func TestAnIngressACLWithNoGuestsHoldsNoRule(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[aclList] = effecttest.Result{Out: []byte(`[{"name":"ws-ingress","description":"` + ingressDescription + `","ingress":null,"egress":null,"config":{}}]`)}
	changes, err := IngressACL(m, values.Incus{BridgeAddress: "10.100.0.1/24"}).Plan(context.Background())
	if err != nil || len(changes) != 0 {
		t.Errorf("changes = %v, err = %v, want none", changes, err)
	}
}

// A guest in the host's slot takes the tailnet's allow to both its addresses, and the host's allow to
// its ssh. A guest of no slot takes neither.
func TestAGuestInTheHostsSlotIsReachedByTheTailnetAndTheHostsSSH(t *testing.T) {
	body := ingressBody(t, values.Incus{BridgeAddress: "10.100.0.1/24", Guests: []values.Guest{inSlot("lab", 10, 2)}})
	for _, want := range []string{"source: 100.64.0.0/10", "source: 10.100.0.1\n", "destination: 10.100.0.10,10.99.2.10\n", "protocol: tcp", "destination_port: \"22\""} {
		if !strings.Contains(body, want) {
			t.Errorf("the ACL lacks %q:\n%s", want, body)
		}
	}
	if n := strings.Count(body, "action: allow"); n != 2 || strings.Contains(body, "drop") {
		t.Errorf("the ACL has %d allows, want the tailnet's and the host's, and no drop:\n%s", n, body)
	}
}

// The tailnet's range is the one source but the host: no allow names a peer's address.
func TestTheIngressACLNamesNoPeer(t *testing.T) {
	body := ingressBody(t, values.Incus{BridgeAddress: "10.100.0.1/24", Guests: []values.Guest{inSlot("lab", 10, 2), inSlot("other", 11, 2)}})
	if n := strings.Count(body, "action: allow"); n != 4 {
		t.Errorf("the ACL has %d allows, want 2 a guest:\n%s", n, body)
	}
	for _, line := range strings.Split(body, "\n") {
		if source, ok := strings.CutPrefix(strings.TrimSpace(line), "source: "); ok && source != "100.64.0.0/10" && source != "10.100.0.1" {
			t.Errorf("the ACL has a source %s, want the tailnet's range and the host's address:\n%s", source, body)
		}
	}
}

func TestAGuestOfNoHostSlotIsNotReachedByTheTailnet(t *testing.T) {
	body := ingressBody(t, values.Incus{BridgeAddress: "10.100.0.1/24", Guests: []values.Guest{{Name: "lab", Address: "10.100.0.10"}}})
	if strings.Contains(body, "100.64.0.0/10") || strings.Contains(body, "tcp") {
		t.Errorf("the ACL holds a tailnet or host rule with no slot:\n%s", body)
	}
}
