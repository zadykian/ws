package tailscale

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/tailnet"
)

// A host with a slot advertises its subnet, and keeps its replies unmasked: a guest sees the tailnet
// address of the device that reached it.
func TestUpAdvertisesTheHostsSlot(t *testing.T) {
	t.Parallel()
	m := nodeMachine(statusJSON("Running", tailnet.HostTag), prefsJSON(0, false, false, "false"))
	call := setAll + "10.99.16.0/21"
	m.Results[strings.TrimPrefix(call, "run ")] = effecttest.Result{}
	u, _ := upOf(m, madeUpKey)
	u.Routes = []string{"10.99.16.0/21"}
	changes, err := u.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("plan = %v, %v; want one change for the route", changes, err)
	}
	if got := changes[0].String(); !strings.Contains(got, "advertised routes") {
		t.Errorf("change %q, want the routes named", got)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.Calls, call) {
		t.Errorf("calls %q, want %q", m.Calls, call)
	}
}

// A settled node with the route holds, and a host that lost its slot takes the route away.
func TestUpSettlesOnTheRouteAndDropsOneThatIsGone(t *testing.T) {
	t.Parallel()
	m := nodeMachine(statusJSON("Running", tailnet.HostTag), prefsWith(`"AdvertiseRoutes": [`+exitJSON+`, "10.99.16.0/21"], "NoSNAT": false`))
	u, _ := upOf(m, madeUpKey)
	u.Routes = []string{"10.99.16.0/21"}
	if changes, err := u.Plan(t.Context()); err != nil || len(changes) != 0 {
		t.Errorf("the node holds the route: plan = %v, %v; want none", changes, err)
	}
	u.Routes = nil
	changes, err := u.Plan(t.Context())
	if err != nil || len(changes) != 1 || !strings.Contains(changes[0].String(), "advertised routes") {
		t.Errorf("the slot is gone: plan = %v, %v; want one change", changes, err)
	}
}

// A host with a VPN advertises its floors beside its slot in one set. A node that holds them, in the
// client's own order, holds.
func TestUpAdvertisesTheFloorsBesideTheSlot(t *testing.T) {
	t.Parallel()
	m := nodeMachine(statusJSON("Running", tailnet.HostTag), prefsWith(`"AdvertiseRoutes": [`+exitJSON+`, "10.99.16.0/21"], "NoSNAT": false`))
	call := setAll + "10.99.16.0/21,198.51.100.0/24,10.20.0.0/16"
	m.Results[strings.TrimPrefix(call, "run ")] = effecttest.Result{}
	u, _ := upOf(m, madeUpKey)
	u.Routes = []string{"10.99.16.0/21", "198.51.100.0/24", "10.20.0.0/16"}
	changes, err := u.Plan(t.Context())
	if err != nil || len(changes) != 1 || !strings.Contains(changes[0].String(), "advertised routes") {
		t.Fatalf("plan = %v, %v; want one change for the routes", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil || !slices.Contains(m.Calls, call) {
		t.Errorf("apply = %v, calls %q; want %q", err, m.Calls, call)
	}
	m = nodeMachine(statusJSON("Running", tailnet.HostTag),
		prefsWith(`"AdvertiseRoutes": [`+exitJSON+`, "10.20.0.0/16", "10.99.16.0/21", "198.51.100.0/24"], "NoSNAT": false`))
	u.M = m
	if changes, err := u.Plan(t.Context()); err != nil || len(changes) != 0 {
		t.Errorf("the node holds the routes: plan = %v, %v; want none", changes, err)
	}
}

// A floor listed twice, or two that mask to one prefix, holds once: the client keeps each route
// once, so a node that holds the routes settles.
func TestUpSettlesOnARouteListedTwice(t *testing.T) {
	t.Parallel()
	m := nodeMachine(statusJSON("Running", tailnet.HostTag),
		prefsWith(`"AdvertiseRoutes": [`+exitJSON+`, "10.20.0.0/16", "10.99.16.0/21"], "NoSNAT": false`))
	u, _ := upOf(m, madeUpKey)
	u.Routes = []string{"10.99.16.0/21", "10.20.0.0/16", "10.20.0.0/16"}
	if changes, err := u.Plan(t.Context()); err != nil || len(changes) != 0 {
		t.Errorf("the node holds the routes: plan = %v, %v; want none", changes, err)
	}
}
