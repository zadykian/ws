package values

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The VPN is a host's: WS_VPN_ENABLED switches it, off by default. On, the load takes the remote
// network's values from the VPN's file, which turns the VPN on.
func TestLoadHostTakesTheVPN(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/etc/ws/values.yml"] = []byte("WS_VPN_ENABLED: true\n")
	m.Files[VPNFile] = []byte("WS_VPN_DNS: 10.20.0.53\nWS_VPN_DOMAINS: [example.internal]\nWS_VPN_FLOORS: [10.20.0.0/16]\n")
	h, err := LoadHost(m, "/etc/ws/values.yml")
	if err != nil || !h.Ikeward.On() || h.Ikeward.DNS != "10.20.0.53" ||
		strings.Join(h.Ikeward.Domains, ",") != "example.internal" || strings.Join(h.Ikeward.Floors, ",") != "10.20.0.0/16" {
		t.Errorf("LoadHost = %+v, %v; want the VPN on, with the file's values", h.Ikeward, err)
	}
	if h, err := ParseHost(nil); err != nil || h.Ikeward.VPN {
		t.Errorf("ParseHost = %+v, %v; want WS_VPN_ENABLED false by default", h.Ikeward, err)
	}
	delete(m.Files, VPNFile)
	if h, err := LoadHost(m, "/etc/ws/values.yml"); err != nil || h.Ikeward.On() {
		t.Errorf("LoadHost with no VPN's file = %+v, %v; want the VPN off", h.Ikeward, err)
	}
}

// A file without WS_VPN_ENABLED, or with it false, turns the VPN off before the task removes the
// VPN's file, so a run without the task drops the relay too. That file is then no part of the load:
// a broken one fails nothing.
func TestAFileWithoutTheSwitchTurnsTheVPNOff(t *testing.T) {
	t.Parallel()
	for _, own := range []string{"---\n", "WS_VPN_ENABLED: false\n"} {
		m := effecttest.NewMachine()
		m.Files["/etc/ws/values.yml"] = []byte(own)
		m.Files[VPNFile] = []byte("WS_VPN_DNS: 10.20.0.53\nWS_VPN_DOMAINS: [example.internal]\nWS_VPN_FLOORS: [10.20.0.0/16]\n")
		h, err := LoadHost(m, "/etc/ws/values.yml")
		if err != nil || h.Ikeward.On() || h.Ikeward.FloorPrefixes() != nil || h.Ikeward.DNS != "" {
			t.Errorf("LoadHost of %q = %+v, %v; want the VPN off and no value of the file", own, h.Ikeward, err)
		}
		m.Files[VPNFile] = []byte("WS_VPN_FLOORS: [10.0.0.0/8]\n")
		if _, err := LoadHost(m, "/etc/ws/values.yml"); err != nil {
			t.Errorf("LoadHost of %q = %v, want the VPN's file left unread", own, err)
		}
	}
	if _, err := ParseHost([]byte("WS_VPN_ENABLED: maybe\n")); err == nil {
		t.Error("ParseHost of WS_VPN_ENABLED: maybe passed, want it refused")
	}
}

// A guest runs no VPN, so its file refuses the VPN's keys but the resolver and domains, which the
// host pushes.
func TestParseRefusesTheVPNsKeys(t *testing.T) {
	t.Parallel()
	for _, line := range []string{
		"WS_VPN_ENABLED: true", "WS_VPN_FLOORS: [10.20.0.0/16]", "WS_IKEWARD_DNS: 10.20.0.53",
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
	t.Parallel()
	m := effecttest.NewMachine()
	g := Guest{Name: "lab"}
	m.Files[g.File()] = []byte("WS_VPN_ENABLED: true\n")
	if _, _, err := g.Read(m); err == nil || !strings.Contains(err.Error(), g.File()) ||
		!strings.Contains(err.Error(), "WS_VPN_ENABLED") {
		t.Errorf("Read = %v, want the key refused, naming %s", err, g.File())
	}
}
