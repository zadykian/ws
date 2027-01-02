package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/resource/ufw"
)

func TestIncusUFWLetsDHCPInAndRoutesTheBridgeAndTheTailnet(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[ufw.UserRules] = nil
	want := []string{
		"ufw allow in on incusbr0 from any to any port 67 proto udp",
		"ufw route allow in on incusbr0 from any to any",
		"ufw route allow in on tailscale0 out on incusbr0 from any to any",
	}
	for _, w := range want {
		m.Results[w+" comment incus: DHCP and routes to and from the guests"] = effecttest.Result{}
	}
	got := applyUnit(t, loadHost(t, kind.Env{M: m}, hostPlaced(t, "")), "state/incus-ufw")
	if len(got) != len(want) {
		t.Fatalf("plan %q, want the three rules", got)
	}
	for _, w := range want {
		if !slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, w) }) {
			t.Errorf("calls %q, want %q", m.Calls, w)
		}
	}
	for _, c := range m.Calls {
		if strings.Contains(c, "53") || strings.Contains(c, "out on") && !strings.Contains(c, "on tailscale0 out on incusbr0") {
			t.Errorf("call %q: DNS stays shut, and no rule but the tailnet's names an out interface", c)
		}
	}
}

// A host with a VPN routes the tailnet out ikeward0 too, under the same comment, so that the rule
// goes with the VPN.
func TestIncusUFWRoutesTheTailnetToTheVPNWhileItIsOn(t *testing.T) {
	t.Parallel()
	const relay = "ufw route allow in on tailscale0 out on ikeward0 from any to any"
	m := effecttest.NewMachine()
	m.Files[ufw.UserRules] = nil
	for _, w := range []string{"ufw allow in on incusbr0 from any to any port 67 proto udp", "ufw route allow in on incusbr0 from any to any",
		"ufw route allow in on tailscale0 out on incusbr0 from any to any", relay} {
		m.Results[w+" comment incus: DHCP and routes to and from the guests"] = effecttest.Result{}
	}
	units := loadHost(t, kind.Env{M: m}, hostPlaced(t, ikewardValues))
	if got := applyUnit(t, units, "state/incus-ufw"); len(got) != 4 {
		t.Fatalf("plan %q, want the three rules and the relay's", got)
	}
	if !slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, relay) }) {
		t.Errorf("calls %q, want %q", m.Calls, relay)
	}
}
