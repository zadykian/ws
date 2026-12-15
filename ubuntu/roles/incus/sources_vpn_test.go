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

// tailnetAccept passes the tailnet's members out ikeward0, the VPN's relay.
const tailnetAccept = `iifname "tailscale0" oifname "ikeward0" accept`

// The guest of WS_IKEWARD_VIA_HOST, by the set vpn4, passes out ikeward0 ahead of the drop, and so
// does the tailnet. A packet from the bridge to a floor drops, whichever guest is private, and with
// none. A NIC keeps ws-egress-vpn until state/incus-guests, long after the table reloads.
func TestGuestOutShutsTheFloorsToAllButTheVPNsGuest(t *testing.T) {
	const acceptVPN4 = `oifname "ikeward0" iifname "incusbr0" ip saddr @vpn4 accept`
	const floorDrop = `iifname "incusbr0" ip daddr { 10.20.0.0/16, 198.51.100.0/24 } drop`
	for private, want := range map[string][]string{
		"lab":   {acceptVPN4, floorDrop, tailnetAccept},
		"build": {acceptVPN4, floorDrop, tailnetAccept},
		"":      {acceptVPN4, floorDrop, tailnetAccept},
	} {
		guests := map[string]string{}
		if private != "" {
			guests[private] = "WS_IKEWARD_VIA_HOST: true\n"
		}
		want = append(append([]string{"type filter hook forward priority -300; policy accept;", dockerDrop}, want...),
			`oifname "ikeward0" drop`)
		got := guestOut(t, vpnProfile+"WS_IKEWARD_FLOORS: [10.20.0.0/16, 198.51.100.0/24]\n", guests)
		if !slices.Equal(got, want) {
			t.Errorf("with %q private, the chain is:\n%s\nwant:\n%s", private, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

// A host with no profile has no floor to drop, and relays nothing from the tailnet, its floors set
// or not.
func TestGuestOutHasNoFloorDropWithNoProfile(t *testing.T) {
	for _, host := range []string{"", "WS_IKEWARD_FLOORS: [10.20.0.0/16]\n"} {
		for _, r := range guestOut(t, host, nil) {
			if strings.Contains(r, "daddr") || strings.Contains(r, "tailscale0") {
				t.Errorf("with %q, the chain holds %q, want no floor's drop and no relay", host, r)
			}
		}
	}
}

// A host with a profile but no floor still relays the tailnet, ahead of the last drop.
func TestGuestOutRelaysTheTailnetWithAProfileAlone(t *testing.T) {
	got := guestOut(t, vpnProfile, nil)
	if len(got) < 2 || got[len(got)-2] != tailnetAccept || got[len(got)-1] != `oifname "ikeward0" drop` {
		t.Errorf("the chain is:\n%s\nwant the relay's accept before the last drop", strings.Join(got, "\n"))
	}
}

// vpn4 holds the private guest's address alone, which the fork service's file adds its forks to,
// and no element with no private guest.
func TestTableWithNoPrivateGuestHoldsAnEmptyVPNSet(t *testing.T) {
	for private, want := range map[string]string{"lab": "elements = { 10.100.0.10 }", "build": "elements = { 10.100.0.11 }", "": ""} {
		guests := map[string]string{}
		if private != "" {
			guests[private] += "WS_IKEWARD_VIA_HOST: true\n"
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
