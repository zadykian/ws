package incus

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

func TestHeldReadsEachGuestsNIC(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[Socket] = nil
	nic := func(addr string) string {
		return fmt.Sprintf(`"expanded_devices":{"eth0":{"type":"nic","ipv4.address":%q},"root":{"type":"disk","path":"/"}}`, addr)
	}
	m.Results[guestList] = effecttest.Result{Out: []byte(`[` +
		`{"name":"main","profiles":["ws"],"config":{},` + nic("10.100.0.10") + `},` +
		`{"name":"main-1","profiles":["ws-fork"],"config":{"` + handles.ParentKey + `":"main"},` + nic("10.100.0.2") + `},` +
		`{"name":"box","profiles":["default"],"config":{},` + nic("10.100.0.50") + `},` +
		`{"name":"new","profiles":["ws"],"config":{},` + nic("") + `}]`)}
	held, err := Held(t.Context(), m)
	if err != nil {
		t.Fatal(err)
	}
	if len(held.Guests) != 1 || held.Guests["main"] != netip.MustParseAddr("10.100.0.10") {
		t.Errorf("Guests = %v, want main at .10 alone", held.Guests)
	}
	var taken []string
	for _, a := range held.Taken {
		taken = append(taken, a.String())
	}
	slices.Sort(taken)
	if strings.Join(taken, " ") != "10.100.0.10 10.100.0.2 10.100.0.50" {
		t.Errorf("Taken = %q, want every NIC's address, a fork's too", taken)
	}
}

func TestHeldReadsNothingWithNoIncus(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	held, err := Held(t.Context(), m)
	if err != nil || len(held.Guests) != 0 || len(held.Taken) != 0 {
		t.Errorf("Held = %+v, %v, want nothing", held, err)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "run incus") }) {
		t.Errorf("calls %q, want no incus run before its socket exists", m.Calls)
	}
}

func TestGuestsNotesAPickedAddress(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results[volumeList] = effecttest.Result{Out: []byte("[]")}
	m.Files["/etc/ws/values.yml"] = []byte("WS_INCUS_GUESTS:\n  - {name: main}\n  - {name: lab, address: 10.100.0.20}\n")
	h, err := values.LoadHost(m, "/etc/ws/values.yml")
	if err != nil {
		t.Fatal(err)
	}
	in, err := h.Incus.Place(values.Held{})
	if err != nil {
		t.Fatal(err)
	}
	out := &effecttest.Out{}
	if _, err := Guests(t.Context(), m, in.Guests, release, out); err != nil {
		t.Fatal(err)
	}
	want := "say: the guest main takes 10.100.0.10 at its create, the lowest address free from .10 now"
	if !slices.Contains(out.Lines, want) || slices.ContainsFunc(out.Lines, func(l string) bool { return strings.Contains(l, "lab") }) {
		t.Errorf("lines %q, want %q alone", out.Lines, want)
	}
}
