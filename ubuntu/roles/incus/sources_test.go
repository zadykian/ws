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

// sourcesGuests are a host's values with two guests, both in the host's slot 9.
const sourcesGuests = "WS_SLOT: 9\nWS_INCUS_GUESTS:\n" +
	"  - {name: lab, address: 10.100.0.10, cpu: 4, memory: 8GiB, disk: 200GiB}\n" +
	"  - {name: build, address: 10.100.0.11, cpu: 2, memory: 4GiB, disk: 100GiB}\n"

// sourcesTable fills the table of sources for the host's values in yml.
func sourcesTable(t *testing.T, yml string) string {
	t.Helper()
	m := effecttest.NewMachine()
	m.Files["/etc/ws/values.yml"] = []byte(yml)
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

// guestChain returns the rules of the table's chain from_guest, a line each.
func guestChain(t *testing.T) []string {
	t.Helper()
	return chainRules(sourcesTable(t, sourcesGuests), "chain from_guest {\n")
}

// chainRules returns the rules of the chain that opens with head in table, a line each.
func chainRules(table, head string) []string {
	_, chain, _ := strings.Cut(table, head)
	chain, _, _ = strings.Cut(chain, "\n    }\n")
	var rules []string
	for line := range strings.Lines(chain) {
		rules = append(rules, strings.TrimSpace(line))
	}
	return rules
}

// A lease is asked from 0.0.0.0. Any other IPv4 source that no guest owns drops, toward a guest's
// slot too. No guest forwards the VPN's replies, and Incus's NAT would let it reach the LAN
// unchanged.
func TestSourcesTableDropsAForeignSource(t *testing.T) {
	got := guestChain(t)
	want := []string{
		"ether type ip ip saddr . iifname @owned4 accept",
		"ether type ip ip saddr { 10.100.0.0/24, 10.99.0.0/20 } drop",
		"ether type ip ip saddr 0.0.0.0 ip daddr 255.255.255.255 udp dport 67 accept",
		"ether type ip drop",
	}
	if len(got) < len(want) || !slices.Equal(got[len(got)-len(want):], want) {
		t.Errorf("the chain ends with:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The table's hooks see the frames of every bridge of the host, Docker's too. A frame enters the
// chain from Incus's bridge alone, as the chain's last rule would cut Docker's containers off.
func TestSourcesTableFiltersIncusBridgeAlone(t *testing.T) {
	table := sourcesTable(t, sourcesGuests)
	scoped := `meta ibrname "` + BridgeName + `" jump from_guest`
	if jumps, ours := strings.Count(table, "jump from_guest"), strings.Count(table, scoped); jumps != 2 || ours != 2 {
		t.Errorf("%d of the %d jumps to from_guest are %q, want both hooks' jumps", ours, jumps, scoped)
	}
}

// The host's VPN is ikeward0, and no forward leaves by it: not a guest's, a container's, nor a
// peer's. The drop ends the chain, with no guest and with two, so a pass may sit before it.
func TestGuestOutDropsEveryForwardOutTheVPN(t *testing.T) {
	for name, yml := range map[string]string{"no guest": "", "two guests": sourcesGuests} {
		rules := chainRules(sourcesTable(t, yml), "table ip ws_guest_out {\n    chain forward {\n")
		if len(rules) == 0 || rules[len(rules)-1] != `oifname "ikeward0" drop` {
			t.Errorf("%s: ws_guest_out's forward chain is\n%s\nwant it to end with the drop out ikeward0",
				name, strings.Join(rules, "\n"))
		}
	}
}

const dockerDrop = `iifname { "docker0", "br-*" } oifname "` + BridgeName + `" ct state != { established, related } drop`

// Docker accepts its bridges' forwards before ufw and masquerades them out of incusbr0 as the
// bridge's address, which ws-ingress allows on TCP 22. So the table drops a container's new
// connection into the bridge, and a spoofed 100.64.0.0/10 source with it.
func TestGuestOutDropsWhatDockerForwardsIntoTheBridge(t *testing.T) {
	for name, yml := range map[string]string{"no guest": "", "two guests": sourcesGuests} {
		rules := chainRules(sourcesTable(t, yml), "table ip ws_guest_out {\n    chain forward {\n")
		if len(rules) < 2 || rules[1] != dockerDrop {
			t.Errorf("%s: ws_guest_out's forward chain is\n%s\nwant %q first", name, strings.Join(rules, "\n"), dockerDrop)
		}
	}
}

// A frame takes no mark: no tunnel of a guest asks for one, and the table of sources only filters.
func TestSourcesTableSetsNoMark(t *testing.T) {
	if table := sourcesTable(t, sourcesGuests); strings.Contains(table, "mark") {
		t.Errorf("the table names a mark:\n%s", table)
	}
}
