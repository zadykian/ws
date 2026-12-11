package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	vpnResolved = "/etc/systemd/resolved.conf.d/ws-vpn.conf"
	vpnLink     = "/etc/systemd/network/10-netplan-eth0.network.d/ws-vpn.conf"
)

// vpnGuestUnits loads the guest's specs for its values file text.
func vpnGuestUnits(t *testing.T, m effect.Machine, u *effecttest.Units, text string) []kind.Unit {
	v, err := values.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return loadSpecs(t, kind.Env{M: m, U: u, Out: &effecttest.Out{}, Data: v, Side: "guest", Self: selfPath})
}

// The guest of WS_IKEWARD_VIA_HOST routes the VPN's domains alone to its resolver, and resolved
// restarts. The file goes once the host's copy holds no resolver.
func TestTheVPNsGuestRoutesItsDomainsToTheVPNsResolver(t *testing.T) {
	m := effecttest.NewMachine()
	u := &effecttest.Units{States: map[string]effect.UnitState{"systemd-resolved.service": {Active: true}}}
	copyOf := "WS_IKEWARD_VIA_HOST: true\nWS_IKEWARD_DNS: 10.20.0.53\nWS_IKEWARD_DOMAINS: [example.internal, corp.example]\n"
	applyUnit(t, vpnGuestUnits(t, m, u, copyOf), "file/ikeward-resolved")
	want := "# Written by github.com/zadykian/ws, whose next run replaces any change made here. The VPN's names\n" +
		"# go to the VPN's resolver, which the host routes out ikeward0. Each domain is a route alone, and\n" +
		"# eth0 takes every other name (ws-vpn.conf in its network's drop-in).\n[Resolve]\nDNS=10.20.0.53\nDomains=~example.internal ~corp.example\n"
	if got := string(m.Files[vpnResolved]); got != want {
		t.Errorf("%s holds\n%s\nwant\n%s", vpnResolved, got, want)
	}
	if got := applyUnit(t, vpnGuestUnits(t, m, u, copyOf), "file/ikeward-resolved"); got != nil {
		t.Errorf("second plan = %q, want none", got)
	}
	applyUnit(t, vpnGuestUnits(t, m, u, ""), "file/ikeward-resolved")
	if _, ok := m.Files[vpnResolved]; ok {
		t.Errorf("%s stays on a guest whose copy holds no resolver", vpnResolved)
	}
	if n := countOf(u.Calls, "restart systemd-resolved.service"); n != 2 {
		t.Errorf("calls %q, want resolved restarted after each change", u.Calls)
	}
}

// The VPN's resolver is global, so it would take each name that no domain routes. The guest's eth0
// takes a route-only "." first, which sends those names to eth0's own resolvers, and networkd
// reloads. The drop-in goes with the resolver's.
func TestTheVPNsGuestKeepsEveryOtherNameOnItsOwnResolvers(t *testing.T) {
	m := effecttest.NewMachine()
	u := &effecttest.Units{States: map[string]effect.UnitState{"systemd-networkd.service": {Active: true}}}
	copyOf := "WS_IKEWARD_VIA_HOST: true\nWS_IKEWARD_DNS: 10.20.0.53\nWS_IKEWARD_DOMAINS: [example.internal]\n"
	applyUnit(t, vpnGuestUnits(t, m, u, copyOf), "file/ikeward-link")
	if got := string(m.Files[vpnLink]); !strings.HasSuffix(got, "[Network]\nDomains=~.\n") {
		t.Errorf("%s holds\n%s\nwant a route-only . for eth0", vpnLink, got)
	}
	if got := applyUnit(t, vpnGuestUnits(t, m, u, copyOf), "file/ikeward-link"); got != nil {
		t.Errorf("second plan = %q, want none", got)
	}
	applyUnit(t, vpnGuestUnits(t, m, u, ""), "file/ikeward-link")
	if _, ok := m.Files[vpnLink]; ok {
		t.Errorf("%s stays on a guest whose copy holds no resolver", vpnLink)
	}
	if n := countOf(u.Calls, "reload systemd-networkd.service"); n != 2 {
		t.Errorf("calls %q, want networkd reloaded after each change", u.Calls)
	}
}

// countOf counts the calls that are call.
func countOf(calls []string, call string) int {
	n := 0
	for _, c := range calls {
		if c == call {
			n++
		}
	}
	return n
}
