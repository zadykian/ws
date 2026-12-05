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

// The guest of WS_PRIVATE_NETWORK passes out ikeward0 ahead of the drop. A packet from the bridge
// to a floor drops, whichever guest is private, and with none. A NIC keeps ws-egress-vpn until
// state/incus-guests, long after the table reloads. The chain holds no link of a guest and no mark.
func TestGuestOutShutsTheFloorsToAllButTheVPNsGuest(t *testing.T) {
	const floorDrop = `iifname "incusbr0" ip daddr { 10.20.0.0/16, 198.51.100.0/24 } drop`
	for private, want := range map[string][]string{
		"lab": {
			`oifname "ikeward0" iifname "incusbr0" ip saddr 10.100.0.10 accept`,
			floorDrop,
		},
		"build": {
			`oifname "ikeward0" iifname "incusbr0" ip saddr 10.100.0.11 accept`,
			floorDrop,
		},
		"": {floorDrop},
	} {
		guests := map[string]string{}
		if private != "" {
			guests[private] = "WS_PRIVATE_NETWORK: true\n"
		}
		want = append(append([]string{"type filter hook forward priority -300; policy accept;", dockerDrop}, want...),
			`oifname "ikeward0" drop`)
		got := guestOut(t, vpnProfile+"WS_IKEWARD_FLOORS: [10.20.0.0/16, 198.51.100.0/24]\n", guests)
		if !slices.Equal(got, want) {
			t.Errorf("with %q private, the chain is:\n%s\nwant:\n%s", private, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		for _, rule := range got {
			if strings.Contains(rule, "wg") || strings.Contains(rule, "mark") {
				t.Errorf("with %q private, a rule names a tunnel link or a mark: %q", private, rule)
			}
		}
	}
}

// A host with no profile has no floor to drop.
func TestGuestOutHasNoFloorDropWithNoProfile(t *testing.T) {
	for _, r := range guestOut(t, "", nil) {
		if strings.Contains(r, "daddr") {
			t.Errorf("the chain holds %q, want no floor's drop", r)
		}
	}
}
