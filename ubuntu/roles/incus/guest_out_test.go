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

// slotGuests are a host's values with two guests, in slot 9.
const slotGuests = "WS_SLOT: 9\nWS_INCUS_GUESTS:\n" +
	"  - {name: lab, address: 10.99.72.10, cpu: 4, memory: 8GiB, disk: 200GiB, docker: 100GiB}\n" +
	"  - {name: build, address: 10.99.72.11, cpu: 2, memory: 4GiB, disk: 100GiB, docker: 100GiB}\n"

// vpnResolver is the VPN's file, but its floors.
const vpnResolver = "WS_VPN_DNS: 10.20.0.53\nWS_VPN_DOMAINS: [example.internal]\n"

// vpnHostFiles puts yml in the host's values file, but its lines of the VPN's keys, which go to the
// VPN's file, where the secrets task writes them. The switch is the host's own, and stays.
func vpnHostFiles(m *effecttest.Machine, yml string) {
	var own, vpn string
	for _, line := range strings.SplitAfter(yml, "\n") {
		if strings.HasPrefix(line, "WS_VPN_") && !strings.HasPrefix(line, "WS_VPN_ENABLED") {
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

// guestOut fills the table's file for the host's values in yml.
func guestOut(t *testing.T, yml string) string {
	t.Helper()
	m := effecttest.NewMachine()
	vpnHostFiles(m, yml)
	h, err := values.LoadHost(m, "/etc/ws/values.yml")
	if err != nil {
		t.Fatal(err)
	}
	table, err := resource.Render(os.DirFS("files"), "guest-out.nft.tmpl", h)
	if err != nil {
		t.Fatal(err)
	}
	return string(table)
}

const (
	// dockerDrop drops a container's new connection into the bridge, as Docker masquerades it as the
	// bridge's address, which ws-ingress allows on every port.
	dockerDrop = `iifname { "docker0", "br-*" } oifname "` + BridgeName + `" ct state != { established, related } drop`
	// floorGuard drops what the bridge sends to a floor by any link but ikeward0.
	floorGuard = `iifname "incusbr0" oifname != "ikeward0" ip daddr { 10.20.0.0/16, 198.51.100.0/24 } drop`
)

// What leaves by ikeward0 is the ACLs', ufw's and Docker's to decide, so the table holds no accept
// and no drop of it. It reads no guest, and with floors the bridge reaches one by ikeward0 alone.
func TestGuestOutDropsDockersBridgesAndGuardsTheFloors(t *testing.T) {
	t.Parallel()
	const on, floors = "WS_VPN_ENABLED: true\n", "WS_VPN_FLOORS: [10.20.0.0/16, 198.51.100.0/24]\n"
	for _, tc := range []struct {
		name, yml string
		want      []string
	}{
		{"no guest", "WS_INCUS_GUESTS: []\n", nil},
		{"no VPN", slotGuests, nil},
		{"floors", slotGuests + on + vpnResolver + floors, []string{floorGuard}},
		{"floors with no WS_VPN_ENABLED", slotGuests + vpnResolver + floors, nil},
		{"WS_VPN_ENABLED with no floors", slotGuests + on, nil},
	} {
		_, chain, _ := strings.Cut(guestOut(t, tc.yml), "table ip ws_guest_out {\n    chain forward {\n")
		chain, after, _ := strings.Cut(chain, "\n    }\n")
		var got []string
		for line := range strings.Lines(chain) {
			got = append(got, strings.TrimSpace(line))
		}
		want := append([]string{"type filter hook forward priority -300; policy accept;", dockerDrop}, tc.want...)
		if !slices.Equal(got, want) || strings.TrimSpace(after) != "}" {
			t.Errorf("%s: the chain is:\n%s\nthen %q, want:\n%s", tc.name, strings.Join(got, "\n"), after, strings.Join(want, "\n"))
		}
	}
}

// Incus holds each guest to its address, so the file declares the one table.
func TestGuestOutIsTheFilesOneTable(t *testing.T) {
	t.Parallel()
	var tables []string
	for line := range strings.Lines(guestOut(t, slotGuests)) {
		if strings.HasPrefix(line, "table ") || strings.HasPrefix(line, "include ") {
			tables = append(tables, strings.TrimSpace(line))
		}
	}
	if want := []string{"table ip ws_guest_out {"}; !slices.Equal(tables, want) {
		t.Errorf("the file holds %q, want %q", tables, want)
	}
}
