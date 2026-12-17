package incus

import (
	"context"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

const netList = "incus network list --format json"

var bridgeValues = values.Incus{BridgeDNS: []string{"9.9.9.9", "1.1.1.1"}}

func TestAMissingBridgeIsCreatedManagedNATedAndWithNoIPv6(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[netList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus network create incusbr0 --type bridge"] = effecttest.Result{}
	changes, err := Bridge(m, bridgeValues).Plan(context.Background())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"ipv4.address: 10.99.0.1/24", `ipv4.nat: "true"`, "ipv6.address: none", "dns.nameservers: 9.9.9.9,1.1.1.1",
	} {
		if !strings.Contains(m.Inputs[0], want) {
			t.Errorf("the bridge's YAML lacks %q:\n%s", want, m.Inputs[0])
		}
	}
	if strings.Contains(m.Inputs[0], "security.acls") {
		t.Errorf("the bridge holds an ACL, which each NIC holds:\n%s", m.Inputs[0])
	}
}

// oneBridge is what incus lists for a bridge it made, with the keys that it fills.
const oneBridge = `[{"name":"eth0","type":"physical","managed":false,"config":{}},
{"name":"incusbr0","description":"ws's bridge for the guests","type":"bridge","managed":true,"status":"Created","used_by":["/1.0/profiles/ws"],
"config":{"ipv4.address":"10.99.0.1/24","ipv4.nat":"true","ipv6.address":"none","dns.nameservers":"9.9.9.9,1.1.1.1",
"volatile.network.ipv4.address":"10.99.0.1"}}]`

// heldACLs is oneBridge as an earlier ws left it, with the ACLs on the bridge.
func heldACLs() string {
	return strings.Replace(oneBridge, `"volatile.network`,
		`"security.acls":"ws-egress,ws-ingress","security.acls.default.egress.action":"drop","security.acls.default.ingress.action":"drop","volatile.network`, 1)
}

// A bridge that holds the ACLs, as before each NIC held them, loses them once the guests' NICs
// hold theirs, and not at the bridge's own unit.
func TestABridgeThatHoldsTheACLsLosesThemAfterTheGuests(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[netList] = effecttest.Result{Out: []byte(heldACLs())}
	if changes, err := Bridge(m, bridgeValues).Plan(context.Background()); err != nil || len(changes) != 0 {
		t.Errorf("the bridge's unit plans %v, err = %v: the ACLs stay until the guests' NICs hold theirs", changes, err)
	}
	changes, err := BridgeACLsOff(m).Plan(context.Background())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	want := "edit the network incusbr0: config.security.acls, config.security.acls.default.egress.action, config.security.acls.default.ingress.action"
	if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != want {
		t.Errorf("first line = %q, want %q", head, want)
	}
}

func TestABridgeThatHoldsItsKeysIsLeftAlone(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[netList] = effecttest.Result{Out: []byte(oneBridge)}
	if changes, err := Bridge(m, bridgeValues).Plan(context.Background()); err != nil || len(changes) != 0 {
		t.Errorf("changes = %v, err = %v, want none", changes, err)
	}
}

// joined is oneBridge with the instances lab and lab-1 on it, the second as Incus names one of
// another project.
var joined = strings.Replace(oneBridge, `["/1.0/profiles/ws"]`,
	`["/1.0/profiles/ws","/1.0/instances/lab","/1.0/instances/lab-1?project=x"]`, 1)

func TestABridgeMovesNotUnderAnInstance(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[netList] = effecttest.Result{Out: []byte(joined)}
	if changes, err := Bridge(m, bridgeValues).Plan(context.Background()); err != nil || len(changes) != 0 {
		t.Errorf("at the held address: changes = %v, err = %v, want none", changes, err)
	}
	moved := bridgeValues
	moved.Slot = 4
	want := "holds 10.99.0.1/24, not WS_SLOT's 10.99.4.1/24, and these instances join it: lab, lab-1. " +
		"Set the old WS_SLOT, or take each guest out of WS_INCUS_GUESTS and run ws ubuntu host guests remove, which removes its forks too"
	if _, err := Bridge(m, moved).Plan(context.Background()); err == nil || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("at another slot: err = %v, want %q", err, want)
	}
}

// A bridge that the profile alone names moves: no guest stands on it.
func TestABridgeOnAnotherSubnetIsEdited(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[netList] = effecttest.Result{Out: []byte(oneBridge)}
	moved := bridgeValues
	moved.Slot = 4
	changes, err := Bridge(m, moved).Plan(context.Background())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "edit the network incusbr0: config.ipv4.address" {
		t.Errorf("first line = %q", head)
	}
}

func TestANetworkOfTheNameThatIsNoManagedBridgeIsRefused(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[netList] = effecttest.Result{Out: []byte(`[{"name":"incusbr0","type":"bridge","managed":false,"config":{}}]`)}
	if _, err := Bridge(m, bridgeValues).Plan(context.Background()); err == nil || !strings.Contains(err.Error(), "no managed bridge") {
		t.Errorf("err = %v", err)
	}
}
