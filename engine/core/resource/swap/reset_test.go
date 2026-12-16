package swap

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
)

// remade applies the remake of a device of 16384 MiB to 64 MiB, and returns its waits and error.
func remade(t *testing.T, m *effecttest.Machine, u *effecttest.Units) ([]time.Duration, error) {
	settle(m, u, 16384)
	var waits []time.Duration
	z := Zram{M: m, U: swapUnits{u, m}, SizeMiB: new(64), Sleep: func(d time.Duration) { waits = append(waits, d) }}
	g := resource.Group{Title: "Swap", Parts: []resource.Resource{z}}
	p, err := g.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	err = g.Apply(t.Context(), p)
	return waits, err
}

func TestZramResetWaitsForADeviceStillOpen(t *testing.T) {
	t.Parallel()
	m, u := zramMachine(zramSwap), &effecttest.Units{}
	m.Results[resetCall] = effecttest.Result{Err: errors.New("Device or resource busy")}
	m.After = map[string]map[string]effecttest.Result{resetCall: {resetCall: {}}}
	waits, err := remade(t, m, u)
	if err != nil {
		t.Fatal(err)
	}
	if got := resets(m); got != 2 || !slices.Equal(waits, []time.Duration{resetPause}) {
		t.Errorf("%d resets with the waits %v, want 2 and one wait of %v", got, waits, resetPause)
	}
	if !u.States[swapUnit].Active {
		t.Error("the swap is off, want it on after the second reset")
	}
}

func TestZramResetGivesUpOnADeviceHeldOpen(t *testing.T) {
	t.Parallel()
	m, u := zramMachine(zramSwap), &effecttest.Units{}
	m.Results[resetCall] = effecttest.Result{Err: errors.New("Device or resource busy")}
	waits, err := remade(t, m, u)
	want := "/dev/zram0 is still held open after 50 resets, with no line of /proc/swaps, " +
		setupUnit + " inactive and " + swapUnit + " active: Device or resource busy"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("apply = %v, want %q", err, want)
	}
	if got := resets(m); got != resetTries || len(waits) != resetTries-1 {
		t.Errorf("%d resets and %d waits, want %d and %d", got, len(waits), resetTries, resetTries-1)
	}
	if slices.Contains(u.Calls, "start "+setupUnit) {
		t.Errorf("units' calls = %q, want no start on a device that kept its size", u.Calls)
	}
}

// The error names what may hold the device: its swap, and its units' states.
func TestZramResetNamesTheSwapThatHoldsTheDevice(t *testing.T) {
	t.Parallel()
	m, u := zramMachine("/dev/zram0\tpartition\t3145724\t0\t-1\n"), &effecttest.Units{}
	m.Results["swapoff -- "+zramDev] = effecttest.Result{}
	m.Results[resetCall] = effecttest.Result{Err: errors.New("Device or resource busy")}
	settle(m, u, 16384)
	u.States = map[string]effect.UnitState{swapUnit: {Active: true}}
	z := Zram{M: m, U: swapUnits{u, m}, SizeMiB: new(64), Sleep: func(time.Duration) {}}
	g := resource.Group{Title: "Swap", Parts: []resource.Resource{z}}
	p, err := g.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := `with /proc/swaps line "/dev/zram0 partition 3145724 0 -1", ` +
		setupUnit + " inactive and " + swapUnit + " active: Device or resource busy"
	if err := g.Apply(t.Context(), p); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("apply = %v, want %q", err, want)
	}
}
