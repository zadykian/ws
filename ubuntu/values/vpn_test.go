package values

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// vpnHost is a host's file with the guests lab and build, and the VPN's file, whose floor holds its
// resolver (hostMachine).
const vpnHost = labAndBuild + "WS_VPN_ENABLED: true\nWS_VPN_DNS: 10.20.0.53\n" +
	"WS_VPN_DOMAINS: [example.internal]\nWS_VPN_FLOORS: [10.20.0.0/16]\n"

// gpuLab is lab's own file.
const gpuLab = "WS_NVIDIA_GPU_ENABLED: true\n"

const plainBuild = "WS_LOCALE: C\n"

// loadErr loads the host's file with the guests' own files, and returns the load's error.
func loadErr(hostFile string, files map[string]string) error {
	m := hostMachine(hostFile, files)
	_, err := LoadHost(m, "/etc/ws/values.yml")
	return err
}

// Every guest reaches the VPN, so no guest's file takes a switch for it. WS_IKEWARD_VIA_HOST fails
// the guest's load as any unknown key does, and another guest keeps its values.
func TestTheVPNsSwitchIsAnUnknownKey(t *testing.T) {
	t.Parallel()
	h := loadedHost(t, vpnHost, map[string]string{"lab": gpuLab + "WS_IKEWARD_VIA_HOST: true\n", "build": plainBuild})
	if _, err := h.Incus.Guests[0].Own(); err == nil || !strings.Contains(err.Error(), "field WS_IKEWARD_VIA_HOST not found") {
		t.Errorf("lab's own values = %v, want the key refused", err)
	}
	if _, err := h.Incus.Guests[1].Own(); err != nil {
		t.Errorf("build's own values = %v, want them read", err)
	}
	if _, err := Parse([]byte("WS_IKEWARD_VIA_HOST: false\n")); err == nil || !strings.Contains(err.Error(), "field WS_IKEWARD_VIA_HOST not found") {
		t.Errorf("Parse = %v, want the key refused", err)
	}
}

func TestTheFloorsAreMaskedPrefixes(t *testing.T) {
	t.Parallel()
	h := loadedHost(t, strings.Replace(vpnHost, "[10.20.0.0/16]", "[10.20.1.0/16]", 1), nil)
	if f := h.Ikeward.FloorPrefixes(); len(f) != 1 || f[0].String() != "10.20.0.0/16" {
		t.Errorf("floors = %v", f)
	}
}

// The host advertises its floors to the tailnet, so the load checks the VPN's file again. It
// refuses a floor over the host's own networks and a resolver outside every floor, quoting
// neither. It refuses a VPN's file without one of its values, and the host's keys in a guest's file.
func TestTheLoadRefusesWhatTheHostCannotGive(t *testing.T) {
	t.Parallel()
	floors := func(f string) string {
		return strings.Replace(vpnHost, "[10.20.0.0/16]", f, 1)
	}
	for name, tc := range map[string]struct {
		host, lab, build, want string
	}{
		"a floor over the slot":    {floors("[10.20.0.0/16, 10.99.9.0/25]"), gpuLab, plainBuild, "the hosts' slots"},
		"a floor over other slots": {floors("[10.20.0.0/16, 10.99.12.0/22]"), gpuLab, plainBuild, "the hosts' slots"},
		"a floor over all":         {floors("[10.0.0.0/8]"), gpuLab, plainBuild, "overlaps"},
		"a floor over the tailnet": {floors("[10.20.0.0/16, 100.100.0.0/16]"), gpuLab, plainBuild, "the tailnet's range"},
		"a resolver outside":       {floors("[10.30.0.0/16]"), gpuLab, plainBuild, VPNFile + ": WS_VPN_DNS lies in no range"},
		"a floor of no range":      {floors("[example.internal]"), gpuLab, plainBuild, "no IPv4 range"},
		"the floors as a scalar":   {floors("10.20.0.0/16"), gpuLab, plainBuild, "line 3: a value of the wrong form"},
		"the domains as a scalar":  {strings.Replace(vpnHost, "[example.internal]", "example.internal", 1), gpuLab, plainBuild, "line 2: a value of the wrong form"},
		"an unknown key":           {vpnHost + "WS_VPN_OTHER: x\n", gpuLab, plainBuild, "field WS_VPN_OTHER not found"},
		"no resolver":              {strings.Replace(vpnHost, "WS_VPN_DNS: 10.20.0.53\n", "", 1), gpuLab, plainBuild, "the VPN needs WS_VPN_DNS"},
		"no domain":                {strings.Replace(vpnHost, "WS_VPN_DOMAINS: [example.internal]\n", "", 1), gpuLab, plainBuild, "WS_VPN_DOMAINS"},
		"no floor":                 {floors("[]"), gpuLab, plainBuild, "at least one range in WS_VPN_FLOORS"},
		"the resolver in the own file": {vpnHost, gpuLab + "WS_VPN_DNS: 10.20.0.53\n", plainBuild,
			"/etc/ws/guests/lab/values.yml holds WS_VPN_DNS"},
		"the domains in the own file": {vpnHost, plainBuild, "WS_VPN_DOMAINS: [example.internal]\n",
			"/etc/ws/guests/build/values.yml holds WS_VPN_DNS or WS_VPN_DOMAINS"},
	} {
		err := loadErr(tc.host, map[string]string{"lab": tc.lab, "build": tc.build})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: LoadHost = %v, want %q", name, err, tc.want)
		}
		if err != nil && (strings.Contains(err.Error(), "10.20.") || strings.Contains(err.Error(), "10.30.") ||
			strings.Contains(err.Error(), "`")) {
			t.Errorf("%s: LoadHost = %v, which quotes a value", name, err)
		}
	}
	for vpn, host := range map[string]string{"on": vpnHost, "off": labAndBuild} {
		if err := loadErr(host, map[string]string{"lab": gpuLab, "build": plainBuild}); err != nil {
			t.Errorf("LoadHost = %v, want a relay's floors, or no VPN, taken", err)
		}
		const want = "/etc/ws/guests/lab/values.yml holds WS_VPN_DNS or WS_VPN_DOMAINS, which the host writes: take them out"
		for _, key := range []string{
			`WS_VPN_DNS: ""`, "WS_VPN_DNS:", "WS_VPN_DOMAINS: []", "<<: {WS_VPN_DNS: 10.20.0.53}",
		} {
			err := loadErr(host, map[string]string{"lab": gpuLab + key + "\n", "build": plainBuild})
			if err == nil || err.Error() != want {
				t.Errorf("the VPN %s, %s in the own file: LoadHost = %v, want %q", vpn, key, err, want)
			}
		}
	}
}

// A guest's file that does not read fails no host's load, a key of the VPN's in it or not.
func TestAnUnreadFileKeepsItsReasonOverTheVPNsKeys(t *testing.T) {
	t.Parallel()
	h := loadedHost(t, vpnHost, map[string]string{"lab": "WS_VPN_DNS:\nWS_OTHER: x\n", "build": plainBuild})
	if _, err := h.Incus.Guests[0].Own(); err == nil || !strings.Contains(err.Error(), "field WS_OTHER not found") {
		t.Errorf("lab's own values = %v, want the unknown key refused", err)
	}
}

// The copy that the host pushes holds the resolver and the domains, which the guest's load takes.
func TestTheGuestsCopyTakesTheResolver(t *testing.T) {
	t.Parallel()
	v, err := Parse([]byte(gpuLab + "WS_VPN_DNS: 10.20.0.53\nWS_VPN_DOMAINS: [example.internal, corp.example]\n"))
	if err != nil || !v.Nvidia.GPU || v.Ikeward.DNS != "10.20.0.53" ||
		strings.Join(v.Ikeward.Domains, ",") != "example.internal,corp.example" {
		t.Errorf("Parse = %+v, %v", v.Ikeward, err)
	}
	for in, want := range map[string]string{
		"WS_VPN_DNS: example.internal\n":      "WS_VPN_DNS is no IPv4 address",
		"WS_VPN_DOMAINS: [\"a b\"]\n":         "no domain's",
		"WS_VPN_DOMAINS: [\"a\\nDNS=1.1\"]\n": "no domain's",
	} {
		if _, err := Parse([]byte(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) = %v, want %q", in, err, want)
		}
	}
}

// A host's own file holds no key of the VPN's values, under the inputs' name or ikeward's: each
// names the secrets' input. A VPN's file without a resolver fails the load.
func TestTheHostsFileRefusesTheVPNsValues(t *testing.T) {
	t.Parallel()
	for key, input := range map[string]string{
		"WS_IKEWARD_DNS: 10.20.0.53": "WS_VPN_DNS", "WS_VPN_DOMAINS: [example.internal]": "WS_VPN_DOMAINS",
		"WS_IKEWARD_FLOORS: [10.20.0.0/16]": "WS_VPN_FLOORS",
	} {
		name, _, _ := strings.Cut(key, ":")
		_, err := ParseHost([]byte("WS_SLOT: 9\n" + key + "\n"))
		if err == nil || !strings.Contains(err.Error(), name+" is a value of the secrets") ||
			!strings.Contains(err.Error(), "fnox set "+input+" --provider age") {
			t.Errorf("ParseHost of %s = %v, want it refused, naming %s", name, err, input)
		}
	}
	m := effecttest.NewMachine()
	m.Files["/etc/ws/values.yml"] = []byte("WS_VPN_ENABLED: true\n")
	m.Files[VPNFile] = []byte("WS_VPN_FLOORS: [10.20.0.0/16]\n")
	if _, err := LoadHost(m, "/etc/ws/values.yml"); err == nil || !strings.Contains(err.Error(), VPNFile+": the VPN needs WS_VPN_DNS") {
		t.Errorf("LoadHost with the floors alone = %v, want the resolver asked", err)
	}
}

// On a host whose VPN is on, the host adds its resolver and domains after every guest's own file,
// and the guest's load reads them back. A guest with no file takes the keys alone. A host whose VPN
// is off pushes neither.
func TestEveryGuestsCopyTakesTheHostsResolver(t *testing.T) {
	t.Parallel()
	h := loadedHost(t, strings.Replace(vpnHost, "[example.internal]", "[example.internal, corp.example]", 1)+oneKey,
		map[string]string{"lab": "---\n" + strings.TrimSuffix(gpuLab, "\n")})
	want := "WS_VPN_DNS: 10.20.0.53\nWS_VPN_DOMAINS: [example.internal, corp.example]\n" + pushedKey
	for _, g := range h.Incus.Guests {
		if keys := g.PushedKeys(); keys != want {
			t.Errorf("%s's keys = %q, want %q", g.Name, keys, want)
		}
	}
	lab, build := h.Incus.Guests[0], h.Incus.Guests[1]
	v, err := Parse(Pushed([]byte("---\n"+strings.TrimSuffix(gpuLab, "\n")), lab.PushedKeys()))
	if err != nil || v.Ikeward.DNS != "10.20.0.53" || len(v.Ikeward.Domains) != 2 || !v.Nvidia.GPU {
		t.Errorf("lab's copy parses to %+v, %v", v, err)
	}
	if v, err := Parse(Pushed(nil, build.PushedKeys())); err != nil || v.Ikeward.DNS != "10.20.0.53" {
		t.Errorf("build's copy, with no own file, parses to %+v, %v", v.Ikeward, err)
	}
	for _, g := range loadedHost(t, labAndBuild+oneKey, map[string]string{"build": plainBuild}).Incus.Guests {
		if keys := g.PushedKeys(); keys != pushedKey {
			t.Errorf("%s's keys on a host whose VPN is off = %q, want the host's alone", g.Name, keys)
		}
	}
	if got := string(Pushed([]byte("A: 1"), "")); got != "A: 1" {
		t.Errorf("a copy with no keys = %q, want the file as it is", got)
	}
}

// The host's resolver and domains reach a guest in each form of its own file that the values'
// parser reads as one mapping.
func TestTheKeysReachTheGuestWhateverTheFilesForm(t *testing.T) {
	t.Parallel()
	for name, own := range map[string]string{
		"a block mapping":  "WS_NVIDIA_GPU_ENABLED: true\n",
		"a flow mapping":   "{WS_NVIDIA_GPU_ENABLED: true}\n",
		"a document's end": "---\n# lab\nWS_NVIDIA_GPU_ENABLED: true\n...\n",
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
	t.Parallel()
	for name, own := range map[string]string{
		"an empty second document": gpuLab + "---\n",
		"a second document":        gpuLab + "---\nWS_LOCALE: C\n",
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
	if _, err := ParseHost([]byte(labAndBuild + "---\n")); err == nil || !strings.Contains(err.Error(), "second YAML document") {
		t.Errorf("ParseHost = %v, want the host's file refused", err)
	}
}
