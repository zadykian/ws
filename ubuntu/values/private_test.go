package values

import (
	"strings"
	"testing"
)

// vpnHost is a host's file with a profile whose floor holds its resolver, and the guests lab and
// build.
const vpnHost = labAndBuild + "WS_IKEWARD_PROFILE: /root/vpn/vpnclient\nWS_IKEWARD_DNS: 10.20.0.53\n" +
	"WS_IKEWARD_DOMAINS: [example.internal]\nWS_IKEWARD_FLOORS: [10.20.0.0/16]\n"

// privateLab is lab's own file with the switch.
const privateLab = "WS_NVIDIA_GPU: true\nWS_IKEWARD_VIA_HOST: true\n"

const plainBuild = "WS_BASE_TIMEZONE: UTC\n"

// loadErr loads the host's file with the guests' own files, and returns the load's error.
func loadErr(hostFile string, files map[string]string) error {
	m := guestMachine(files)
	m.Files["/etc/ws/values.yml"] = []byte(hostFile)
	_, err := LoadHost(m, "/etc/ws/values.yml")
	return err
}

func TestAHostWithAFloorGivesOneGuestTheVPN(t *testing.T) {
	h := loadedHost(t, vpnHost, map[string]string{"lab": privateLab, "build": plainBuild})
	g, ok := h.Incus.ViaHostGuest()
	if !ok || g.Name != "lab" || !g.ViaHost() || h.Incus.Guests[1].ViaHost() {
		t.Errorf("ViaHostGuest = %s, %v; want lab alone", g.Name, ok)
	}
	if f := h.Ikeward.FloorPrefixes(); len(f) != 1 || f[0].String() != "10.20.0.0/16" {
		t.Errorf("floors = %v", f)
	}
	if _, ok := loadedHost(t, vpnHost, nil).Incus.ViaHostGuest(); ok {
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
		"two switches": {vpnHost, privateLab, plainBuild + "WS_IKEWARD_VIA_HOST: true\n",
			"WS_IKEWARD_VIA_HOST is on in lab and build"},
		"no floor":                 {floors("[]"), privateLab, plainBuild, "WS_IKEWARD_FLOORS is empty"},
		"a floor over the bridge":  {floors("[10.20.0.0/16, 10.100.0.0/16]"), privateLab, plainBuild, "the bridge's subnet"},
		"a floor over the slots":   {floors("[10.0.0.0/8]"), privateLab, plainBuild, "overlaps"},
		"a floor over the cable":   {floors("[10.20.0.0/16, 10.77.0.0/29]"), privateLab, plainBuild, "the cable's subnet"},
		"a floor over the tailnet": {floors("[10.20.0.0/16, 100.64.0.0/10]"), privateLab, plainBuild, "the tailnet's range"},
		"a resolver outside":       {floors("[10.30.0.0/16]"), privateLab, plainBuild, "WS_IKEWARD_DNS 10.20.0.53 lies in no range"},
		"the resolver in the own file": {vpnHost, privateLab + "WS_IKEWARD_DNS: 10.20.0.53\n", plainBuild,
			"/etc/ws/guests/lab/values.yml holds WS_IKEWARD_DNS"},
		"the domains in the own file": {vpnHost, plainBuild, "WS_IKEWARD_DOMAINS: [example.internal]\n",
			"/etc/ws/guests/build/values.yml holds WS_IKEWARD_DNS or WS_IKEWARD_DOMAINS"},
	} {
		err := loadErr(tc.host, map[string]string{"lab": tc.lab, "build": tc.build})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: LoadHost = %v, want %q", name, err, tc.want)
		}
	}
}

// The copy that the host pushes holds the resolver and the domains, which the guest's load takes.
func TestTheGuestsCopyTakesTheResolver(t *testing.T) {
	v, err := Parse([]byte(privateLab + "WS_IKEWARD_DNS: 10.20.0.53\nWS_IKEWARD_DOMAINS: [example.internal, corp.example]\n"))
	if err != nil || !v.Ikeward.ViaHost || v.Ikeward.DNS != "10.20.0.53" ||
		strings.Join(v.Ikeward.Domains, ",") != "example.internal,corp.example" {
		t.Errorf("Parse = %+v, %v", v.Ikeward, err)
	}
	for in, want := range map[string]string{
		"WS_IKEWARD_DNS: example.internal\n":      "WS_IKEWARD_DNS",
		"WS_IKEWARD_DOMAINS: [\"a b\"]\n":         "no domain's name",
		"WS_IKEWARD_DOMAINS: [\"a\\nDNS=1.1\"]\n": "no domain's name",
	} {
		if _, err := Parse([]byte(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) = %v, want %q", in, err, want)
		}
	}
}

// A host with a profile and no guest of WS_IKEWARD_VIA_HOST still advertises its floors to the
// tailnet, so the load refuses the same floors and resolver.
func TestTheLoadRefusesWhatTheRelayCannotAdvertise(t *testing.T) {
	plain := map[string]string{"lab": plainBuild, "build": plainBuild}
	for name, tc := range map[string]struct{ floors, want string }{
		"a floor over the slots":   {"[10.20.0.0/16, 10.99.8.0/22]", "the hosts' slots"},
		"a floor over the tailnet": {"[10.20.0.0/16, 100.100.0.0/16]", "the tailnet's range"},
		"a resolver outside":       {"[10.30.0.0/16]", "WS_IKEWARD_DNS 10.20.0.53 lies in no range"},
	} {
		err := loadErr(strings.Replace(vpnHost, "[10.20.0.0/16]", tc.floors, 1), plain)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: LoadHost = %v, want %q", name, err, tc.want)
		}
	}
	for _, host := range []string{vpnHost, strings.Replace(vpnHost, "[10.20.0.0/16]", "[]", 1)} {
		if err := loadErr(host, plain); err != nil {
			t.Errorf("LoadHost = %v, want a relay's floors, or none, taken", err)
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

// On a host with a profile, the host adds its resolver and domains after every guest's own file, and
// the guest's load reads them back. A guest with no file takes the keys alone. A host with no
// profile pushes none.
func TestEveryGuestsCopyTakesTheHostsResolver(t *testing.T) {
	h := loadedHost(t, strings.Replace(vpnHost, "[example.internal]", "[example.internal, corp.example]", 1),
		map[string]string{"lab": "---\n" + strings.TrimSuffix(privateLab, "\n")})
	want := "WS_IKEWARD_DNS: 10.20.0.53\nWS_IKEWARD_DOMAINS: [example.internal, corp.example]\n"
	for _, g := range h.Incus.Guests {
		if keys := g.PushedKeys(); keys != want {
			t.Errorf("%s's keys = %q, want %q", g.Name, keys, want)
		}
	}
	lab, build := h.Incus.Guests[0], h.Incus.Guests[1]
	v, err := Parse(Pushed([]byte("---\n"+strings.TrimSuffix(privateLab, "\n")), lab.PushedKeys()))
	if err != nil || v.Ikeward.DNS != "10.20.0.53" || len(v.Ikeward.Domains) != 2 || !v.Nvidia.GPU {
		t.Errorf("lab's copy parses to %+v, %v", v, err)
	}
	if v, err := Parse(Pushed(nil, build.PushedKeys())); err != nil || v.Ikeward.DNS != "10.20.0.53" {
		t.Errorf("build's copy, with no own file, parses to %+v, %v", v.Ikeward, err)
	}
	for _, g := range loadedHost(t, labAndBuild, map[string]string{"build": plainBuild}).Incus.Guests {
		if keys := g.PushedKeys(); keys != "" {
			t.Errorf("%s's keys on a host with no profile = %q, want none", g.Name, keys)
		}
	}
	if got := string(Pushed([]byte("A: 1"), "")); got != "A: 1" {
		t.Errorf("a copy with no keys = %q, want the file as it is", got)
	}
}

// The host's resolver and domains reach a guest in each form of its own file that the values'
// parser reads as one mapping.
func TestTheKeysReachTheGuestWhateverTheFilesForm(t *testing.T) {
	for name, own := range map[string]string{
		"a block mapping":  "WS_NVIDIA_GPU: true\n",
		"a flow mapping":   "{WS_NVIDIA_GPU: true}\n",
		"a document's end": "---\n# lab\nWS_NVIDIA_GPU: true\n...\n",
	} {
		lab := loadedHost(t, vpnHost, map[string]string{"lab": own, "build": plainBuild}).Incus.Guests[0]
		v, err := Parse(Pushed([]byte(own), lab.PushedKeys()))
		if err != nil || v.Ikeward.DNS != "10.20.0.53" || strings.Join(v.Ikeward.Domains, ",") != "example.internal" ||
			!v.Nvidia.GPU {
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
		if _, err := lab.Own(); err == nil || !strings.Contains(err.Error(), "/etc/ws/guests/lab/values.yml: ") ||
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
