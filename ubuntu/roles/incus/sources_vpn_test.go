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

// vpnResolver is the VPN's file, but its floors.
const vpnResolver = "WS_VPN_DNS: 10.20.0.53\nWS_VPN_DOMAINS: [example.internal]\n"

// vpnHostFiles puts yml in the host's values file, but its lines of the VPN's keys, which go to the
// VPN's file, where the secrets task writes them.
func vpnHostFiles(m *effecttest.Machine, yml string) {
	var own, vpn string
	for _, line := range strings.SplitAfter(yml, "\n") {
		if strings.HasPrefix(line, "WS_VPN_") {
			vpn += line
		} else {
			own += line
		}
	}
	m.Files["/etc/ws/values.yml"] = []byte(own)
	if vpn != "" {
		m.Files[values.VPNFile] = []byte(vpn)
	}
}

// guestOutTable returns the table of sources for lab and build, with host added to the host's
// values and each guest's own file from guests.
func guestOutTable(t *testing.T, host string, guests map[string]string) string {
	m := effecttest.NewMachine()
	vpnHostFiles(m, sourcesGuests+host)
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

// floorGuard drops what the bridge sends to a floor by any link but ikeward0.
const floorGuard = `iifname "incusbr0" oifname != "ikeward0" ip daddr { 10.20.0.0/16, 198.51.100.0/24 } drop`

// What leaves by ikeward0 is the ACLs', ufw's and Docker's to decide, so ws_guest_out holds no
// accept and no drop of it. With floors, the bridge reaches one by ikeward0 alone.
func TestGuestOutLeavesTheVPNToTheACLsWithTheFloorGuardAlone(t *testing.T) {
	for _, tc := range []struct {
		name, host string
		want       []string
	}{
		{"floors", "WS_VPN: true\n" + vpnResolver + "WS_VPN_FLOORS: [10.20.0.0/16, 198.51.100.0/24]\n", []string{floorGuard}},
		{"floors with no WS_VPN", vpnResolver + "WS_VPN_FLOORS: [10.20.0.0/16]\n", nil},
		{"WS_VPN with no floors", "WS_VPN: true\n", nil},
		{"no VPN", "", nil},
	} {
		want := append([]string{"type filter hook forward priority -300; policy accept;", dockerDrop}, tc.want...)
		if got := guestOut(t, tc.host, nil); !slices.Equal(got, want) {
			t.Errorf("%s: the chain is:\n%s\nwant:\n%s", tc.name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

// ws_guest_out holds no set: no guest's address decides what leaves by ikeward0.
func TestGuestOutHoldsNoSet(t *testing.T) {
	_, out, _ := strings.Cut(guestOutTable(t, "WS_VPN: true\n"+vpnResolver+"WS_VPN_FLOORS: [10.20.0.0/16]\n", nil),
		"table ip ws_guest_out {\n")
	if strings.Contains(out, "set ") {
		t.Errorf("ws_guest_out holds a set:\n%s", out)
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
