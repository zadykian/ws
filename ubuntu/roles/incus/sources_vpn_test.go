package incus

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/values"
)

// vpnProfile is the host's profile, but its floors.
const vpnProfile = "WS_IKEWARD_PROFILE: /root/vpn/c\nWS_IKEWARD_DNS: 10.20.0.53\nWS_IKEWARD_DOMAINS: [example.internal]\n"

// guestOut returns ws_guest_out's rules for lab and build, with host added to the host's values
// and each guest's own file from guests.
func guestOut(t *testing.T, host string, guests map[string]string) []string {
	m := effecttest.NewMachine()
	m.Files["/etc/ws/values.yml"] = []byte(sourcesGuests + host)
	for name, yml := range guests {
		m.Files["/etc/ws/guests/"+name+"/values.yml"] = []byte(yml)
	}
	h, err := values.LoadHost(m, "/etc/ws/values.yml")
	if err != nil {
		t.Fatal(err)
	}
	table, err := resource.Render(os.DirFS("files"), "sources.nft.tmpl", h)
	if err != nil {
		t.Fatal(err)
	}
	return chainRules(string(table), "table ip ws_guest_out {\n    chain forward {\n")
}

// The guest of WS_PRIVATE_NETWORK passes out ikeward0 ahead of the drop, and no tunnel does. A
// packet from the bridge to a floor by another link drops, whichever guest is private, and with
// none. A NIC keeps ws-egress-vpn until state/incus-guests, long after the table reloads. A guest's
// own tunnel stays open, as a floor may cover the slots.
func TestGuestOutShutsTheFloorsToAllButTheVPNsGuest(t *testing.T) {
	const floorDrop = `iifname "incusbr0" oifname != "wg1" ip daddr { 10.20.0.0/16, 198.51.100.0/24 } drop`
	for private, want := range map[string][]string{
		"lab": {
			`oifname "wg1" meta mark != 4097 drop`,
			`oifname "ikeward0" iifname "incusbr0" ip saddr 10.100.0.10 accept`,
			floorDrop,
		},
		"build": {
			`oifname "wg1" meta mark != 4097 drop`,
			`oifname "ikeward0" iifname "incusbr0" ip saddr 10.100.0.11 accept`,
			floorDrop,
		},
		"": {`oifname "wg1" meta mark != 4097 drop`, floorDrop},
	} {
		guests := map[string]string{"lab": "WS_TUNNEL_ADDRESS: 10.99.1.1/24\n"}
		if private != "" {
			guests[private] += "WS_PRIVATE_NETWORK: true\n"
		}
		want = append(append([]string{"type filter hook forward priority -300; policy accept;", dockerDrop}, want...),
			`oifname "ikeward0" drop`)
		got := guestOut(t, vpnProfile+"WS_IKEWARD_FLOORS: [10.20.0.0/16, 198.51.100.0/24]\n", guests)
		if !slices.Equal(got, want) {
			t.Errorf("with %q private, the chain is:\n%s\nwant:\n%s", private, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		for _, rule := range got {
			if strings.Contains(rule, "wg") && strings.Contains(rule, "ikeward0") {
				t.Errorf("with %q private, a tunnel's rule names the VPN: %q", private, rule)
			}
		}
	}
}

// Each guest's tunnel stays open, and a host with no profile has no floor to drop.
func TestGuestOutFloorDropSparesEachTunnel(t *testing.T) {
	guests := map[string]string{"lab": "WS_TUNNEL_ADDRESS: 10.99.1.1/24\n", "build": "WS_TUNNEL_ADDRESS: 10.99.2.1/24\n"}
	for host, want := range map[string]string{
		vpnProfile + "WS_IKEWARD_FLOORS: [10.0.0.0/8]\n": `iifname "incusbr0" oifname != "wg1" oifname != "wg2" ip daddr { 10.0.0.0/8 } drop`,
		"": "",
	} {
		var got string
		for _, r := range guestOut(t, host, guests) {
			if strings.Contains(r, "daddr") {
				got = r
			}
		}
		if got != want {
			t.Errorf("the floor's drop is %q, want %q", got, want)
		}
	}
}
