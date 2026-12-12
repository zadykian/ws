package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/incus"
	"github.com/zadykian/ws/ubuntu/values"
)

// The units' values place a guest that writes no address, so each template renders one: the
// lowest from .10 before Incus is in, and its NIC's after.
func TestTheUnitsPlaceAGuestWithNoAddress(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files["/v.yml"] = []byte("WS_INCUS_GUESTS:\n  - {name: lab}\n  - {name: box, address: 10.100.0.10}\n")
	placed := func() string {
		t.Helper()
		data, err := hostSide("/v.yml").Values(t.Context(), m)
		if err != nil {
			t.Fatal(err)
		}
		g := data.(values.Host).Incus.Guests[0]
		return g.Address + " " + g.RoutedAddress()
	}
	if got := placed(); got != "10.100.0.11 10.99.0.11" {
		t.Errorf("with no Incus: lab at %q, want the pick past box's .10", got)
	}
	m.Files[incus.Socket] = nil
	m.Results["incus list --format json"] = effecttest.Result{Out: []byte(`[{"name":"lab","profiles":["ws"],"config":{},` +
		`"expanded_devices":{"eth0":{"type":"nic","ipv4.address":"10.100.0.30"}}}]`)}
	if got := placed(); got != "10.100.0.30 10.99.0.30" {
		t.Errorf("with lab held: at %q, want its NIC's", got)
	}
	m.Files["/v.yml"] = []byte("WS_INCUS_GUESTS:\n  - {name: lab}\n  - {name: box, address: 10.100.0.30}\n")
	if _, err := hostSide("/v.yml").Values(t.Context(), m); err == nil || !strings.Contains(err.Error(), "/v.yml: WS_INCUS_GUESTS: box writes 10.100.0.30") {
		t.Errorf("values = %v, want box's address refused", err)
	}
}

// A list that writes each address reads no Incus.
func TestAWrittenListReadsNoIncus(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files[incus.Socket] = nil
	m.Files[hostVars] = []byte("WS_INCUS_GUESTS:\n  - {name: lab, address: 10.100.0.10}\n")
	if _, err := placedHost(t.Context(), m, hostVars); err != nil {
		t.Fatal(err)
	}
	for _, c := range m.Calls {
		if strings.HasPrefix(c, "run incus") || strings.HasPrefix(c, "stat ") {
			t.Errorf("a written list ran %q", c)
		}
	}
}
