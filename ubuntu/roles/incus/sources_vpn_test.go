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

// floorGuard drops what the bridge sends to a floor by any link but ikeward0.
const floorGuard = `iifname "incusbr0" oifname != "ikeward0" ip daddr { 10.20.0.0/16, 198.51.100.0/24 } drop`

// What leaves by ikeward0 is the ACLs', ufw's and Docker's to decide, so ws_guest_out holds no
// accept and no drop of it. With floors, the bridge reaches one by ikeward0 alone, whichever guest
// takes WS_IKEWARD_VIA_HOST.
func TestGuestOutLeavesTheVPNToTheACLsWithTheFloorGuardAlone(t *testing.T) {
	floors := vpnProfile + "WS_IKEWARD_FLOORS: [10.20.0.0/16, 198.51.100.0/24]\n"
	for _, tc := range []struct {
		name, host, private string
		want                []string
	}{
		{"floors", floors, "", []string{floorGuard}},
		{"floors and lab private", floors, "lab", []string{floorGuard}},
		{"a profile alone", vpnProfile, "", nil},
		{"floors and no profile", "WS_IKEWARD_FLOORS: [10.20.0.0/16]\n", "", nil},
		{"no VPN", "", "", nil},
	} {
		guests := map[string]string{}
		if tc.private != "" {
			guests[tc.private] = "WS_IKEWARD_VIA_HOST: true\n"
		}
		want := append([]string{"type filter hook forward priority -300; policy accept;", dockerDrop}, tc.want...)
		if got := guestOut(t, tc.host, guests); !slices.Equal(got, want) {
			t.Errorf("%s: the chain is:\n%s\nwant:\n%s", tc.name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

// ws_guest_out holds no set: no guest's address decides what leaves by ikeward0.
func TestGuestOutHoldsNoSet(t *testing.T) {
	_, out, _ := strings.Cut(guestOutTable(t, vpnProfile+"WS_IKEWARD_FLOORS: [10.20.0.0/16]\n", map[string]string{"lab": "WS_IKEWARD_VIA_HOST: true\n"}),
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
