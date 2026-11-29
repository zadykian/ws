package incus

import (
	"os"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/values"
)

// privateTable renders the table of sources for lab with the switch in slot 1, and build in none.
func privateTable(t *testing.T) string {
	m := effecttest.NewMachine()
	m.Files["/etc/ws/values.yml"] = []byte(sourcesGuests + "WS_IKEWARD_PROFILE: /root/vpn/c\nWS_IKEWARD_DNS: 10.20.0.53\n" +
		"WS_IKEWARD_DOMAINS: [example.internal]\nWS_IKEWARD_FLOORS: [10.20.0.0/16, 198.51.100.0/24]\n")
	m.Files["/etc/ws/guests/lab/values.yml"] = []byte("WS_TUNNEL_ADDRESS: 10.99.1.1/24\nWS_PRIVATE_NETWORK: true\n")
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

// The guest of WS_PRIVATE_NETWORK and its tunnel pass out ikeward0 ahead of the drop, and the VPN's
// replies reach its peers. Its packet to a floor by another link drops.
func TestTheVPNsGuestPassesOutIkeward0(t *testing.T) {
	got := chainRules(privateTable(t), "table ip ws_guest_out {\n    chain forward {\n")
	want := []string{
		"type filter hook forward priority -300; policy accept;",
		`iifname "ikeward0" oifname "wg1" ct state established,related accept`,
		`oifname "wg1" meta mark != 4097 drop`,
		`oifname "ikeward0" iifname "incusbr0" ip saddr 10.100.0.10 accept`,
		`oifname "ikeward0" iifname "wg1" accept`,
		"ip saddr { 10.100.0.10, 10.99.1.1 } ip daddr { 10.20.0.0/16, 198.51.100.0/24 } drop",
		`oifname "ikeward0" drop`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the chain is:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
