package cli

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// A LAN that holds the host's slot stops the run before the bridge takes the subnet. The bridge's
// own route passes, as on a second run.
func TestALANOverTheHostsSlotIsRefused(t *testing.T) {
	t.Parallel()
	plan := func(routes string) error {
		m := effecttest.NewMachine()
		m.Results["ip -j -4 route show table all"] = effecttest.Result{Out: []byte(routes)}
		for _, u := range incusUnits(t, m) {
			if u.Name == "state/incus-routes" {
				_, err := u.Step.Plan(t.Context())
				return err
			}
		}
		t.Fatal("no unit state/incus-routes")
		return nil
	}
	if err := plan(`[{"dst":"10.99.0.0/24","dev":"incusbr0","scope":"link"},{"dst":"10.99.1.0/24","dev":"eth0","scope":"link"}]`); err != nil {
		t.Errorf("with the bridge's own route: %v, want none", err)
	}
	want := "10.99.0.0/24 would overlap these routes: 10.99.0.0/16 dev eth0 table main. " +
		"Set another WS_SLOT in the host's values and in the Mac's file of the server, or take the host off that network."
	if err := plan(`[{"dst":"10.99.0.0/16","dev":"eth0","scope":"link"}]`); err == nil || err.Error() != want {
		t.Errorf("on a LAN over the slot: %v, want %q", err, want)
	}
}
