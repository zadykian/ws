package values

import (
	"strings"
	"testing"
)

// vpnHost is a host's file with a profile whose floor holds its resolver, and the guests lab and
// build.
const vpnHost = labAndBuild + "WS_IKEWARD_PROFILE: /root/vpn/vpnclient\nWS_IKEWARD_DNS: 10.20.0.53\n" +
	"WS_IKEWARD_DOMAINS: [example.internal]\nWS_IKEWARD_FLOORS: [10.20.0.0/16]\n"

// privateLab is lab's own file with the switch and a peer that it forwards.
const privateLab = "WS_TUNNEL_ADDRESS: 10.99.1.1/24\nWS_TUNNEL_PORT: 51821\nWS_PRIVATE_NETWORK: true\n" +
	"WS_IKEWARD_FORWARD_FROM: [10.99.1.2]\n"

const plainBuild = "WS_TUNNEL_ADDRESS: 10.99.2.1/24\nWS_TUNNEL_PORT: 51822\n"

// loadErr loads the host's file with the guests' own files, and returns the load's error.
func loadErr(hostFile string, files map[string]string) error {
	m := guestMachine(files)
	m.Files["/etc/ws/values.yml"] = []byte(hostFile)
	_, err := LoadHost(m, "/etc/ws/values.yml")
	return err
}

func TestAHostWithAFloorGivesOneGuestTheVPN(t *testing.T) {
	h := loadedHost(t, vpnHost, map[string]string{"lab": privateLab, "build": plainBuild})
	g, ok := h.Incus.PrivateGuest()
	if !ok || g.Name != "lab" || !g.Private() || h.Incus.Guests[1].Private() {
		t.Errorf("PrivateGuest = %s, %v; want lab alone", g.Name, ok)
	}
	if f := h.Ikeward.FloorPrefixes(); len(f) != 1 || f[0].String() != "10.20.0.0/16" {
		t.Errorf("floors = %v", f)
	}
	if _, ok := loadedHost(t, vpnHost, nil).Incus.PrivateGuest(); ok {
		t.Error("a host whose guests hold no switch gave one the VPN")
	}
}

func TestTheLoadRefusesWhatTheHostCannotGive(t *testing.T) {
	floors := func(f string) string {
		return strings.Replace(vpnHost, "[10.20.0.0/16]", f, 1)
	}
	for name, tc := range map[string]struct {
		host, lab, build, want string
	}{
		"no profile": {labAndBuild, privateLab, plainBuild, "no WS_IKEWARD_PROFILE"},
		"two switches": {vpnHost, privateLab, plainBuild + "WS_PRIVATE_NETWORK: true\n",
			"WS_PRIVATE_NETWORK is on in lab and build"},
		"peers without the switch": {vpnHost, plainBuild, "WS_TUNNEL_ADDRESS: 10.99.1.1/24\nWS_IKEWARD_FORWARD_FROM: [10.99.1.2]\n",
			"without WS_PRIVATE_NETWORK"},
		"a malformed peer, no profile": {labAndBuild, "WS_TUNNEL_ADDRESS: 10.99.1.1/24\nWS_IKEWARD_FORWARD_FROM: [10.99.1.x]\n", plainBuild,
			`"10.99.1.x", which is not an IPv4 address`},
		"a peer of no tunnel":     {vpnHost, strings.Replace(privateLab, "10.99.1.2]", "10.99.1.9]", 1), plainBuild, "no peer's address"},
		"no floor":                {floors("[]"), privateLab, plainBuild, "WS_IKEWARD_FLOORS is empty"},
		"a floor over the bridge": {floors("[10.20.0.0/16, 10.100.0.0/16]"), privateLab, plainBuild, "the bridge's subnet"},
		"a floor over the slots":  {floors("[10.0.0.0/8]"), privateLab, plainBuild, "overlaps"},
		"a floor over the cable":  {floors("[10.20.0.0/16, 10.77.0.0/29]"), privateLab, plainBuild, "the cable's subnet"},
		"a resolver outside":      {floors("[10.30.0.0/16]"), privateLab, plainBuild, "WS_IKEWARD_DNS 10.20.0.53 lies in no range"},
		"the resolver in the own file": {vpnHost, privateLab + "WS_PRIVATE_DNS: 10.20.0.53\n", plainBuild,
			"/etc/ws/guests/lab/values.yml holds WS_PRIVATE_DNS"},
		"the domains in the own file": {vpnHost, plainBuild, "WS_TUNNEL_ADDRESS: 10.99.1.1/24\nWS_PRIVATE_DOMAINS: [example.internal]\n",
			"/etc/ws/guests/build/values.yml holds WS_PRIVATE_DNS or WS_PRIVATE_DOMAINS"},
	} {
		err := loadErr(tc.host, map[string]string{"lab": tc.lab, "build": tc.build})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: LoadHost = %v, want %q", name, err, tc.want)
		}
	}
}

// The copy that the host pushes holds the resolver and the domains, which the guest's load takes.
func TestTheGuestsCopyTakesTheResolver(t *testing.T) {
	v, err := Parse([]byte(privateLab + "WS_PRIVATE_DNS: 10.20.0.53\nWS_PRIVATE_DOMAINS: [example.internal, corp.example]\n"))
	if err != nil || !v.Ikeward.Private || v.Ikeward.PrivateDNS != "10.20.0.53" ||
		strings.Join(v.Ikeward.PrivateDomains, ",") != "example.internal,corp.example" {
		t.Errorf("Parse = %+v, %v", v.Ikeward, err)
	}
	for in, want := range map[string]string{
		"WS_PRIVATE_DNS: example.internal\n":      "WS_PRIVATE_DNS",
		"WS_PRIVATE_DOMAINS: [\"a b\"]\n":         "no domain's name",
		"WS_PRIVATE_DOMAINS: [\"a\\nDNS=1.1\"]\n": "no domain's name",
	} {
		if _, err := Parse([]byte(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) = %v, want %q", in, err, want)
		}
	}
}

func TestAFloorIsAnIPv4Range(t *testing.T) {
	_, err := ParseHost([]byte(strings.Replace(vpnHost, "[10.20.0.0/16]", "[example.internal]", 1)))
	if err == nil || !strings.Contains(err.Error(), "no IPv4 range") {
		t.Errorf("ParseHost = %v, want the floor refused", err)
	}
	if _, err := ParseHost([]byte("WS_IKEWARD_FLOORS: [x]\n")); err != nil {
		t.Errorf("ParseHost with no profile = %v, want nothing checked", err)
	}
}

// The host adds its resolver and domains after the own file of the guest of WS_PRIVATE_NETWORK, and
// the guest's load reads them back. Another guest's copy is its own file alone.
func TestTheVPNsGuestsCopyTakesTheHostsResolver(t *testing.T) {
	h := loadedHost(t, strings.Replace(vpnHost, "[example.internal]", "[example.internal, corp.example]", 1),
		map[string]string{"lab": "---\n" + strings.TrimSuffix(privateLab, "\n"), "build": plainBuild})
	lab, build := h.Incus.Guests[0], h.Incus.Guests[1]
	if keys := build.PushedKeys(); keys != "" {
		t.Errorf("build's keys = %q, want none", keys)
	}
	keys := lab.PushedKeys()
	if want := "WS_PRIVATE_DNS: 10.20.0.53\nWS_PRIVATE_DOMAINS: [example.internal, corp.example]\n"; keys != want {
		t.Errorf("lab's keys = %q, want %q", keys, want)
	}
	v, err := Parse(Pushed([]byte("---\n"+strings.TrimSuffix(privateLab, "\n")), lab.PushedKeys()))
	if err != nil || v.Ikeward.PrivateDNS != "10.20.0.53" || len(v.Ikeward.PrivateDomains) != 2 || !v.Ikeward.Private {
		t.Errorf("the copy parses to %+v, %v", v.Ikeward, err)
	}
	if got := string(Pushed([]byte("A: 1"), "")); got != "A: 1" {
		t.Errorf("a copy with no keys = %q, want the file as it is", got)
	}
}

// The host's resolver and domains reach the guest of WS_PRIVATE_NETWORK in each form of its own
// file that the values' parser reads as one mapping.
func TestTheKeysReachTheGuestWhateverTheFilesForm(t *testing.T) {
	for name, own := range map[string]string{
		"a block mapping":  privateLab,
		"a flow mapping":   "{WS_TUNNEL_ADDRESS: 10.99.1.1/24, WS_TUNNEL_PORT: 51821, WS_PRIVATE_NETWORK: true, WS_IKEWARD_FORWARD_FROM: [10.99.1.2]}\n",
		"a document's end": "---\n# lab\n" + privateLab + "...\n",
	} {
		lab := loadedHost(t, vpnHost, map[string]string{"lab": own, "build": plainBuild}).Incus.Guests[0]
		v, err := Parse(Pushed([]byte(own), lab.PushedKeys()))
		if err != nil || v.Ikeward.PrivateDNS != "10.20.0.53" || strings.Join(v.Ikeward.PrivateDomains, ",") != "example.internal" ||
			!v.Ikeward.Private || v.Tunnel.Port != 51821 {
			t.Errorf("%s: the copy parses to %+v, %v", name, v.Ikeward, err)
		}
	}
}

// The host and the guest refuse a file of two YAML documents by its name. No load reads the
// second, and the host's keys would land there.
func TestAValuesFileIsOneDocument(t *testing.T) {
	for name, own := range map[string]string{
		"an empty second document": privateLab + "---\n",
		"a second document":        privateLab + "---\nWS_BASE_TIMEZONE: UTC\n",
	} {
		lab := loadedHost(t, vpnHost, map[string]string{"lab": own, "build": plainBuild}).Incus.Guests[0]
		if _, err := lab.Resolved(); err == nil || !strings.Contains(err.Error(), "/etc/ws/guests/lab/values.yml: ") ||
			!strings.Contains(err.Error(), "second YAML document") {
			t.Errorf("%s: the host's load = %v, want the file refused by its name", name, err)
		}
		m := guestMachine(nil)
		m.Files["/etc/ws/values.yml"] = Pushed([]byte(own), lab.PushedKeys())
		if _, err := Load(m, "/etc/ws/values.yml"); err == nil || !strings.Contains(err.Error(), "/etc/ws/values.yml: ") ||
			!strings.Contains(err.Error(), "second YAML document") {
			t.Errorf("%s: the guest's load = %v, want the file refused by its name", name, err)
		}
	}
	if _, err := ParseHost([]byte(vpnHost + "---\n")); err == nil || !strings.Contains(err.Error(), "second YAML document") {
		t.Errorf("ParseHost = %v, want the host's file refused", err)
	}
}
