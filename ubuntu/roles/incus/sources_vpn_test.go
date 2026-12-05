package incus

import (
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

// vpnProfile is the host's profile, but its floors.
const vpnProfile = "WS_IKEWARD_PROFILE: /root/vpn/c\nWS_IKEWARD_DNS: 10.20.0.53\nWS_IKEWARD_DOMAINS: [example.internal]\n"

// guestOutTable returns the table of sources for lab and build, with host added to the host's
// values and each guest's own file from guests.
func guestOutTable(t *testing.T, host string, guests map[string]string) string {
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
	return string(table)
}

// guestOut returns ws_guest_out's rules for lab and build, as guestOutTable fills the table.
func guestOut(t *testing.T, host string, guests map[string]string) []string {
	_, out, _ := strings.Cut(guestOutTable(t, host, guests), "table ip ws_guest_out {\n")
	return chainRules(out, "    chain forward {\n")
}

// The guest of WS_PRIVATE_NETWORK, by the set vpn4, and its tunnel pass out ikeward0 ahead of the drop, and the VPN's
// replies reach its peers. A packet from the bridge to a floor by another link drops, whichever
// guest is private, and with none. A NIC keeps ws-egress-vpn until state/incus-guests, long after
// the table reloads. A guest's own tunnel stays open, as a floor may cover the slots.
func TestGuestOutShutsTheFloorsToAllButTheVPNsGuest(t *testing.T) {
	const acceptVPN4 = `oifname "ikeward0" iifname "incusbr0" ip saddr @vpn4 accept`
	const floorDrop = `iifname "incusbr0" oifname != "wg1" ip daddr { 10.20.0.0/16, 198.51.100.0/24 } drop`
	for private, want := range map[string][]string{
		"lab": {
			`iifname "ikeward0" oifname "wg1" ct state established,related accept`,
			`oifname "wg1" meta mark != 4097 drop`,
			acceptVPN4,
			`oifname "ikeward0" iifname "wg1" accept`,
			floorDrop,
		},
		"build": {
			`oifname "wg1" meta mark != 4097 drop`,
			acceptVPN4,
			floorDrop,
		},
		"": {`oifname "wg1" meta mark != 4097 drop`, acceptVPN4, floorDrop},
	} {
		guests := map[string]string{"lab": "WS_TUNNEL_ADDRESS: 10.99.1.1/24\n"}
		if private != "" {
			guests[private] += "WS_PRIVATE_NETWORK: true\n"
		}
		want = append(append([]string{"type filter hook forward priority -300; policy accept;"}, want...),
			`oifname "ikeward0" drop`)
		got := guestOut(t, vpnProfile+"WS_IKEWARD_FLOORS: [10.20.0.0/16, 198.51.100.0/24]\n", guests)
		if !slices.Equal(got, want) {
			t.Errorf("with %q private, the chain is:\n%s\nwant:\n%s", private, strings.Join(got, "\n"), strings.Join(want, "\n"))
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

// vpn4 holds the private guest's address alone, which the fork service's file adds its forks to,
// and no element with no private guest.
func TestTableWithNoPrivateGuestHoldsAnEmptyVPNSet(t *testing.T) {
	for private, want := range map[string]string{"lab": "elements = { 10.100.0.10 }", "build": "elements = { 10.100.0.11 }", "": ""} {
		guests := map[string]string{"lab": "WS_TUNNEL_ADDRESS: 10.99.1.1/24\n"}
		if private != "" {
			guests[private] += "WS_PRIVATE_NETWORK: true\n"
		}
		_, set, _ := strings.Cut(guestOutTable(t, vpnProfile+"WS_IKEWARD_FLOORS: [10.20.0.0/16]\n", guests), "set vpn4 {\n")
		set, _, _ = strings.Cut(set, "\n    }\n")
		got := ""
		for line := range strings.Lines(set) {
			if line = strings.TrimSpace(line); strings.HasPrefix(line, "elements") {
				got = line
			}
		}
		if got != want || !strings.Contains(set, "type ipv4_addr") {
			t.Errorf("with %q private, vpn4 is %q, want %q", private, set, want)
		}
	}
}

// The table's last statement includes the fork service's file, so that a reload, in the same
// transaction, keeps the running forks' elements. A boot that finds no file loads the table.
func TestTableIncludesTheForksFile(t *testing.T) {
	table := strings.TrimSpace(guestOutTable(t, "", nil))
	last := table[strings.LastIndex(table, "\n")+1:]
	glob, ok := strings.CutPrefix(last, "include ")
	glob = strings.Trim(glob, `"`)
	if match, err := path.Match(glob, handles.ForkSets); !ok || err != nil || !match {
		t.Errorf("the table ends with %q, want an include of %s", last, handles.ForkSets)
	}
}
