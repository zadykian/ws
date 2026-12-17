package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	guestOutFile = "/usr/local/lib/ws/incus/guest-out.nft"
	// guestOutInForce and guestOutLoads are the commands of service/incus-guest-out's drift, as the
	// fake keys them.
	guestOutInForce = "nft list table ip ws_guest_out"
	guestOutLoads   = `unshare --net sh -c nft -f "$1" && nft list table ip ws_guest_out sh ` + guestOutFile
)

// guestOutMachine is a machine whose table checks, with the table in force as in.
func guestOutMachine(in string) (*effecttest.Machine, *effecttest.Units) {
	m := effecttest.NewMachine()
	m.Results["/usr/sbin/nft -c -f "+guestOutFile+".ws-check"] = effecttest.Result{}
	m.Results[guestOutInForce] = effecttest.Result{Out: []byte(in)}
	m.Results[guestOutLoads] = effecttest.Result{Out: []byte("chain\n")}
	return m, &effecttest.Units{States: map[string]effect.UnitState{"incus-guest-out.service": {Active: true}}}
}

func TestGuestOutIsRequiredByIncus(t *testing.T) {
	t.Parallel()
	m, _ := guestOutMachine("chain\n")
	applyUnit(t, incusUnits(t, m), "service/incus-guest-out")
	unit := string(m.Files["/etc/systemd/system/incus-guest-out.service"])
	if !strings.Contains(unit, "\nRequiredBy=incus.service\n") || !strings.Contains(unit, "\nBefore=") {
		t.Errorf("the unit:\n%s\nwant Incus to require it, so a failed load keeps the guests down", unit)
	}
}

func TestGuestOutIsCheckedByNftBeforeItGoesLive(t *testing.T) {
	t.Parallel()
	m, _ := guestOutMachine("chain\n")
	applyUnit(t, incusUnits(t, m), "service/incus-guest-out")
	if !slices.Contains(m.Calls, "root /usr/sbin/nft -c -f "+guestOutFile+".ws-check") {
		t.Errorf("calls %q, want the new file checked by nft", m.Calls)
	}
}

func TestGuestOutReloadsWhereTheTableInForceDiffers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in      string
		reloads bool
	}{{"chain\n", false}, {"chain flushed by hand\n", true}} {
		m, u := guestOutMachine(tc.in)
		// The file and the unit are in place, so that only the drift is left to plan.
		applyUnit(t, incusUnits(t, m), "service/incus-guest-out")
		v, err := values.ParseHost(nil)
		if err != nil {
			t.Fatal(err)
		}
		if v.Incus, err = v.Incus.Place(values.Held{}); err != nil {
			t.Fatal(err)
		}
		units := loadSpecs(t, kind.Env{M: m, U: u, Out: &effecttest.Out{}, Data: v, Side: "host", Self: selfPath})
		applyUnit(t, units, "service/incus-guest-out")
		got := slices.ContainsFunc(u.Calls, func(c string) bool {
			return strings.Contains(c, "incus-guest-out.service") && c != "enable incus-guest-out.service"
		})
		if got != tc.reloads {
			t.Errorf("in force %q: unit calls %q, want a reload or restart %t", tc.in, u.Calls, tc.reloads)
		}
	}
}
