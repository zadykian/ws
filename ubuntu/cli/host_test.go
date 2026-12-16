package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/incus"
	"github.com/zadykian/ws/ubuntu/values"
)

// placedBy returns the units' values at vars on m, placed as a template that reads an address
// places them.
func placedBy(t *testing.T, m *effecttest.Machine, vars string) (values.Host, error) {
	t.Helper()
	data, err := hostSide(vars).Values(t.Context(), m)
	if err != nil {
		t.Fatal(err)
	}
	return data.(values.Host).Placed()
}

// The units' values place a guest that writes no address, so each template renders one: the
// lowest from .10 before Incus is in, and its NIC's after.
func TestTheUnitsPlaceAGuestWithNoAddress(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/v.yml"] = []byte("WS_INCUS_GUESTS:\n  - {name: lab}\n  - {name: box, address: 10.100.0.10}\n")
	placed := func() string {
		t.Helper()
		h, err := placedBy(t, m, "/v.yml")
		if err != nil {
			t.Fatal(err)
		}
		g := h.Incus.Guests[0]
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
	if _, err := placedBy(t, m, "/v.yml"); err == nil || !strings.Contains(err.Error(), "/v.yml: WS_INCUS_GUESTS: box writes 10.100.0.30") {
		t.Errorf("placed = %v, want box's address refused", err)
	}
}

// An Incus that does not answer fails the units that read a guest's address alone, by a refusal
// that names the way out. The other units' values load.
func TestAnIncusThatFailsFailsTheAddressesAlone(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/v.yml"] = []byte("WS_INCUS_GUESTS:\n  - {name: lab}\n")
	m.Files[incus.Socket] = nil
	m.Results["incus list --format json"] = effecttest.Result{Err: errors.New("Error: Failed to connect to local daemon")}
	data, err := hostSide("/v.yml").Values(t.Context(), m)
	if err != nil {
		t.Fatalf("values = %v, want them loaded", err)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "run incus") }) {
		t.Errorf("calls = %q, want no read of Incus before an address is read", m.Calls)
	}
	_, err = data.(values.Host).Placed()
	if err == nil || !strings.Contains(err.Error(), "reading the guests' addresses from Incus: Error: Failed to connect") ||
		!strings.Contains(err.Error(), "write each guest's address in WS_INCUS_GUESTS of /v.yml") {
		t.Errorf("placed = %v, want Incus and the way out named", err)
	}
}

// A list that writes each address reads no Incus.
func TestAWrittenListReadsNoIncus(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[incus.Socket] = nil
	m.Files[hostVars] = []byte("WS_INCUS_GUESTS:\n  - {name: lab, address: 10.100.0.10}\n")
	if _, err := placedHost(t.Context(), m); err != nil {
		t.Fatal(err)
	}
	for _, c := range m.Calls {
		if strings.HasPrefix(c, "run incus") || strings.HasPrefix(c, "stat ") {
			t.Errorf("a written list ran %q", c)
		}
	}
}
