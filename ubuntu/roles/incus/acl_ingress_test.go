package incus

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

// ingressBody plans IngressACL for the guests of in against no ACL, applies the create, and returns
// the ACL's body.
func ingressBody(t *testing.T, in values.Incus) string {
	t.Helper()
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results[aclList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus network acl create ws-ingress"] = effecttest.Result{}
	acl, err := IngressACL(t.Context(), m, in)
	if err != nil {
		t.Fatal(err)
	}
	changes, err := acl.Plan(context.Background())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	return m.Inputs[0]
}

// guestAt is the guest name at the address 10.99.16.last, in slot 2.
func guestAt(name string, last int) values.Guest {
	return values.Guest{Name: name, Address: fmt.Sprintf("10.99.16.%d", last)}
}

// The bridge address reaches the bridge's subnet on every port, as ssh jumps to a guest and Caddy
// dials its server from it. The rule names no guest, so a fork takes it too, and it stands with no
// guest.
func TestTheHostReachesEveryPortOfTheBridgesSubnet(t *testing.T) {
	t.Parallel()
	body := ingressBody(t, values.Incus{Slot: 2})
	want := "    - action: allow\n      description: " + hostDescription + "\n      destination: 10.99.16.0/21\n" +
		"      source: 10.99.16.1\n      state: enabled\n"
	if !strings.Contains(body, want) || strings.Count(body, "action: allow") != 1 {
		t.Errorf("the ACL lacks the bridge address's rule alone, with no protocol or port:\n%s", body)
	}
}

// The tailnet's allows name the listed guests alone, so a fork of the same subnet takes none. No
// source but the tailnet's range and the host's bridge address is let in.
func TestTheTailnetReachesEachListedGuestAndNoFork(t *testing.T) {
	t.Parallel()
	body := ingressBody(t, values.Incus{Slot: 2, Guests: []values.Guest{guestAt("lab", 10), guestAt("other", 11)}})
	var acl struct {
		Ingress []struct{ Action, Source, Destination string }
	}
	if err := yaml.Unmarshal([]byte(body), &acl); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range acl.Ingress {
		got = append(got, r.Action+" "+r.Source+" "+r.Destination)
	}
	want := []string{"allow 10.99.16.1 10.99.16.0/21", "allow 100.64.0.0/10 10.99.16.10", "allow 100.64.0.0/10 10.99.16.11"}
	if !slices.Equal(got, want) {
		t.Errorf("the ACL's rules are %q, want %q", got, want)
	}
}
