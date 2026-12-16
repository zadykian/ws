package tailscale_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/tailscale"
)

const lookupLine = "dscacheutil -q host -a name ws.internal"

func TestLookupGivesTheFirstIPv4AddressOrNone(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		result effecttest.Result
		want   string
	}{
		"an address": {effecttest.Result{Out: []byte("name: ws.internal\nipv6_address: fd00::1\nip_address: 10.99.0.1\n\nname: ws.internal\nip_address: 10.99.0.2\n")}, "10.99.0.1"},
		"no entry":   {effecttest.Result{}, "none"},
		"a failure":  {effecttest.Result{Out: []byte("ip_address: 10.99.0.1\n"), Err: errors.New("exit status 1")}, "none"},
	} {
		m := effecttest.NewMachine()
		m.Results[lookupLine] = tc.result
		if got := tailscale.Lookup(t.Context(), m, "ws"); got != tc.want {
			t.Errorf("%s: Lookup = %q; want %q", name, got, tc.want)
		}
	}
}

// A VM reads no tailnet, so it asks nothing.
func TestLookupOnAVMAsksNothing(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["sysctl -n kern.hv_vmm_present"] = effecttest.Result{Out: []byte("1\n")}
	if got := tailscale.Lookup(t.Context(), m, "ws"); got != "-" || slices.Contains(m.Calls, "run "+lookupLine) {
		t.Errorf("Lookup = %q, calls %q; want - and no lookup", got, m.Calls)
	}
}
