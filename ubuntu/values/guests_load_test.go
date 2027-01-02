package values

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const labAndBuild = `WS_SLOT: 9
WS_INCUS_GUESTS:
  - {name: lab, address: 10.99.72.10, cpu: 4, memory: 8GiB, disk: 200GiB, docker: 100GiB}
  - {name: build, address: 10.99.72.11, cpu: 2, memory: 4GiB, disk: 100GiB, docker: 100GiB}
`

// guestMachine holds each guest's own values file.
func guestMachine(files map[string]string) *effecttest.Machine {
	m := effecttest.NewMachine()
	for name, text := range files {
		m.Files["/etc/ws/guests/"+name+"/values.yml"] = []byte(text)
	}
	return m
}

// hostMachine is guestMachine with the host's file. The file's lines of the VPN's keys go to
// VPNFile, where the secrets task writes them. The switch is the host's own, and stays.
func hostMachine(hostFile string, files map[string]string) *effecttest.Machine {
	m := guestMachine(files)
	var own, vpn string
	for _, line := range strings.SplitAfter(hostFile, "\n") {
		if strings.HasPrefix(line, "WS_VPN_") && !strings.HasPrefix(line, "WS_VPN_ENABLED") {
			vpn += line
		} else {
			own += line
		}
	}
	m.Files["/etc/ws/values.yml"] = []byte(own)
	if vpn != "" {
		m.Files[VPNFile] = []byte(vpn)
	}
	return m
}

// loadedHost loads the host's file with each guest's own file, as the host's commands do.
func loadedHost(t *testing.T, hostFile string, files map[string]string) Host {
	m := hostMachine(hostFile, files)
	h, err := LoadHost(m, "/etc/ws/values.yml")
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// A WS_TUNNEL_* key fails on each side, as any unknown key does.
func TestATunnelKeyIsAnUnknownKeyOnEachSide(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"WS_TUNNEL_ADDRESS: 10.99.1.1/24\n", "WS_TUNNEL_PORT: 51820\n", "WS_TUNNEL_PEERS: []\n"} {
		if _, err := Parse([]byte(key)); err == nil || !strings.Contains(err.Error(), "field "+strings.SplitN(key, ":", 2)[0]+" not found") {
			t.Errorf("Parse(%q) = %v, want the unknown key refused", key, err)
		}
		if _, err := ParseHost([]byte(key)); err == nil || !strings.Contains(err.Error(), "field "+strings.SplitN(key, ":", 2)[0]+" not found") {
			t.Errorf("ParseHost(%q) = %v, want the unknown key refused", key, err)
		}
	}
}

// A WS_CABLE_* key fails on each side, as any unknown key does.
func TestACableKeyIsAnUnknownKeyOnEachSide(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"WS_CABLE_INTERFACE", "WS_CABLE_SERVICE"} {
		data := []byte(key + ": enp5s0\n")
		if _, err := Parse(data); err == nil || !strings.Contains(err.Error(), "field "+key+" not found") {
			t.Errorf("Parse(%s) = %v, want the unknown key refused", key, err)
		}
		if _, err := ParseHost(data); err == nil || !strings.Contains(err.Error(), "field "+key+" not found") {
			t.Errorf("ParseHost(%s) = %v, want the unknown key refused", key, err)
		}
	}
}

// The load holds a bad guest file as the guest's reason, so that the roles that need no values of
// the guest's run with it. Own names the file, and another guest keeps its own values.
func TestTheLoadKeepsAGuestWithABadFileAndOwnNamesIt(t *testing.T) {
	t.Parallel()
	h := loadedHost(t, labAndBuild, map[string]string{"lab": "WS_NO_SUCH_KEY: x\n", "build": "WS_LOCALE: C\n"})
	if len(h.Incus.Guests) != 2 {
		t.Fatalf("guests = %+v, want both", h.Incus.Guests)
	}
	if _, err := h.Incus.Guests[0].Own(); err == nil || !strings.Contains(err.Error(), h.Incus.Guests[0].File()) {
		t.Errorf("lab's reason = %v, want it to name its file", err)
	}
	if _, err := h.Incus.Guests[1].Own(); err != nil {
		t.Errorf("build's own values = %v, want them read", err)
	}
}

func TestAGuestHoldsItsOwnValuesInMemoryAndAnUnloadedOneHasNone(t *testing.T) {
	t.Parallel()
	own := Default()
	own.Nvidia.GPU = true
	g := Guest{Name: "lab", Address: "10.99.0.10"}.WithOwn(own)
	if got, err := g.Own(); err != nil || !got.Nvidia.GPU {
		t.Errorf("own = %+v, %v, want the values given", got, err)
	}
	if _, err := (Guest{Name: "lab"}).Own(); err == nil || !strings.Contains(err.Error(), "not loaded") {
		t.Errorf("an unloaded guest: err = %v", err)
	}
}
