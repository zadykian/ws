package values

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

func goodIkeward() Ikeward {
	return Ikeward{Profile: "/root/vpn/vpnclient", DNS: "10.20.0.53", Domains: []string{"example.internal"},
		Floors: []string{"10.20.0.0/16"}}
}

func TestIkewardRefusesWhatTheRoleCannotUse(t *testing.T) {
	if err := goodIkeward().check(); err != nil {
		t.Fatalf("good values: %v", err)
	}
	for name, tc := range map[string]struct {
		change func(*Ikeward)
		want   string
	}{
		"relative profile":  {func(v *Ikeward) { v.Profile = "vpn/vpnclient" }, "not an absolute path"},
		"a quote":           {func(v *Ikeward) { v.Profile = `/a", interface = "eth9` }, "WS_IKEWARD_PROFILE"},
		"a backslash":       {func(v *Ikeward) { v.Profile = `/a\b` }, "a backslash"},
		"a newline":         {func(v *Ikeward) { v.Profile = "/a\nb" }, "a control character"},
		"no resolver":       {func(v *Ikeward) { v.DNS = "" }, "WS_IKEWARD_DNS"},
		"no domain":         {func(v *Ikeward) { v.Domains = nil }, "WS_IKEWARD_DOMAINS"},
		"no floor":          {func(v *Ikeward) { v.Floors = nil }, "a profile needs at least one range in WS_IKEWARD_FLOORS"},
		"a resolver's name": {func(v *Ikeward) { v.DNS = "dns.example.internal" }, "is not an IPv4 address"},
		"a domain's space":  {func(v *Ikeward) { v.Domains = []string{"a b"} }, "no domain's name"},
	} {
		v := goodIkeward()
		tc.change(&v)
		if err := v.check(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error %v, want one naming %q", name, err, tc.want)
		}
	}
}

func TestIkewardUnsetChecksNothing(t *testing.T) {
	if err := (Ikeward{DNS: "", Domains: nil}).check(); err != nil {
		t.Errorf("check = %v, want none without a profile", err)
	}
}

func TestParseHostRefusesABadIkeward(t *testing.T) {
	data := "WS_IKEWARD_PROFILE: /root/vpn/vpnclient\nWS_IKEWARD_DOMAINS: [example.internal]\n"
	if _, err := ParseHost([]byte(data)); err == nil || !strings.Contains(err.Error(), "WS_IKEWARD_DNS") {
		t.Errorf("ParseHost = %v, want the resolver missing", err)
	}
}

// The VPN is a host's: its file takes the profile and the remote network's values.
func TestParseHostTakesTheVPN(t *testing.T) {
	h, err := ParseHost([]byte("WS_IKEWARD_PROFILE: /root/vpn/vpnclient\nWS_IKEWARD_DNS: 10.20.0.53\n" +
		"WS_IKEWARD_DOMAINS: [example.internal]\nWS_IKEWARD_FLOORS: [10.20.0.0/16]\n"))
	want := goodIkeward()
	if err != nil || h.Ikeward.Profile != want.Profile || h.Ikeward.DNS != want.DNS ||
		strings.Join(h.Ikeward.Domains, ",") != "example.internal" || strings.Join(h.Ikeward.Floors, ",") != "10.20.0.0/16" {
		t.Errorf("ParseHost = %+v, %v; want %+v", h.Ikeward, err, want)
	}
}

// A guest runs no VPN, so its file refuses the VPN's keys but the resolver and domains, which the
// host pushes.
func TestParseRefusesTheVPNsKeys(t *testing.T) {
	for _, line := range []string{
		"WS_IKEWARD_PROFILE: /root/vpn/vpnclient", "WS_IKEWARD_FLOORS: [10.20.0.0/16]",
		"WS_IKEWARD_FORWARD_FROM: [10.99.1.2]",
	} {
		key, _, _ := strings.Cut(line, ":")
		if _, err := Parse([]byte(line + "\n")); err == nil || !strings.Contains(err.Error(), "field "+key) {
			t.Errorf("Parse of %s = %v, want it refused as no key of a guest's", key, err)
		}
	}
}

// The host reads a guest's own file as the guest does, so a VPN's key there fails the read, naming
// the file.
func TestAGuestsOwnFileRefusesTheVPNsKeys(t *testing.T) {
	m := effecttest.NewMachine()
	g := Guest{Name: "lab"}
	m.Files[g.File()] = []byte("WS_IKEWARD_PROFILE: /root/vpn/vpnclient\n")
	if _, _, err := g.Read(m); err == nil || !strings.Contains(err.Error(), g.File()) ||
		!strings.Contains(err.Error(), "WS_IKEWARD_PROFILE") {
		t.Errorf("Read = %v, want the key refused, naming %s", err, g.File())
	}
}
