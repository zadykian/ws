package swap

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
)

// rootCalls are root's swapoffs and resets of the device among h's calls, "swapoff" or "reset".
func rootCalls(h *host) []string {
	var calls []string
	for _, c := range h.m.Calls {
		switch c {
		case "root " + swapoffCall:
			calls = append(calls, "swapoff")
		case "root " + resetCall:
			calls = append(calls, "reset")
		}
	}
	return calls
}

// remade makes h's device again at 64 MiB. It fails the test where the swap is off or of another
// size, or where a second plan has a change.
func remade(t *testing.T, h *host) {
	t.Helper()
	got, err := apply(t, h, new(64))
	if want := "make /dev/zram0 again"; err != nil || !slices.Contains(got, want) {
		t.Fatalf("apply = %q, %v, want %q in it", got, err, want)
	}
	if h.size() != "67108864" || !h.swapped() {
		t.Errorf("the device has %s bytes, its swap on = %v, want 67108864 and true", h.size(), h.swapped())
	}
	if got, err := apply(t, h, new(64)); got != nil || err != nil {
		t.Errorf("a second plan = %q, %v, want none", got, err)
	}
}

// No restart: the unit stops, ws resets the device, and the unit and the swap start.
func TestZramOfAnotherSizeIsMadeAgain(t *testing.T) {
	t.Parallel()
	h := settled(16384)
	remade(t, h)
	if want := []string{"daemon-reload", "stop " + setupUnit, "start " + setupUnit, "start " + swapUnit}; !slices.Equal(h.u.Calls, want) {
		t.Errorf("units' calls = %q, want %q", h.u.Calls, want)
	}
	if got, want := rootCalls(h), []string{"reset"}; !slices.Equal(got, want) {
		t.Errorf("root's calls = %q, want %q: the stop swapped the device off", got, want)
	}
	if got := string(h.m.Files[confPath]); !strings.HasSuffix(got, "zram-size = 64\n") {
		t.Errorf("the generator's config:\n%s", got)
	}
}

// udev opens the device as its swap goes off. The kernel then refuses the reset of the unit's own
// stop, and ws's first one. The generator's swap of a new host runs with the package's stop.
func TestZramHeldOpenAsItsSwapGoesOffIsMadeAgain(t *testing.T) {
	t.Parallel()
	h := packaged(4096)
	h.held = 2
	remade(t, h)
	if slices.Contains(h.u.Calls, "reset-failed "+setupUnit) {
		t.Errorf("units' calls = %q, want no failure of the unit, which a notifier would send", h.u.Calls)
	}
	if want := []time.Duration{resetPause}; !slices.Equal(h.waits, want) {
		t.Errorf("waits = %v, want %v", h.waits, want)
	}
}

// A run that ended before its reload left both files right and the package's stop loaded.
func TestZramLoadsTheDropInThatACutShortRunWrote(t *testing.T) {
	t.Parallel()
	h := settled(64)
	h.m.Files[sizePath] = []byte("4294967296\n")
	h.stop, h.held = resetCall, 2
	h.state(setupUnit, effect.UnitState{Active: true, NeedsReload: true})
	remade(t, h)
	if want := []string{"daemon-reload", "stop " + setupUnit, "start " + setupUnit, "start " + swapUnit}; !slices.Equal(h.u.Calls, want) {
		t.Errorf("units' calls = %q, want %q", h.u.Calls, want)
	}
}

// Another unit's start pulls the swap back after the stop, before ws's reset. It swaps to a
// device that the stop reset, and fails on one that kept its size. One that comes while the unit
// still stops cancels the stop's job, and leaves a unit that the next try stops.
func TestZramThatAnotherUnitsStartPulledInIsMadeAgain(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		held     int
		canceled bool
		stops    int
	}{
		"swapped to again":       {stops: 1},
		"failed on its old size": {held: 1, stops: 1},
		"canceled the stop":      {canceled: true, stops: 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := settled(16384)
			h.pulls, h.held, h.canceled = 1, c.held, c.canceled
			remade(t, h)
			stops := slices.DeleteFunc(slices.Clone(h.u.Calls), func(call string) bool { return call != "stop "+setupUnit })
			if len(stops) != c.stops {
				t.Errorf("units' calls = %q, want %d stops of the setup unit", h.u.Calls, c.stops)
			}
		})
	}
}

// GitHub's AWS runners boot with a swap on the device that no unit owns, so no stop swaps it off.
func TestZramThatNoUnitOwnsIsSwappedOffThenMadeAgain(t *testing.T) {
	t.Parallel()
	h := settled(3072)
	h.u.States = nil
	remade(t, h)
	if got, want := rootCalls(h), []string{"swapoff", "reset"}; !slices.Equal(got, want) {
		t.Errorf("root's calls = %q, want %q", got, want)
	}
	if want := []string{"daemon-reload", "start " + setupUnit, "start " + swapUnit}; !slices.Equal(h.u.Calls, want) {
		t.Errorf("units' calls = %q, want %q: no stop of a unit that does not run", h.u.Calls, want)
	}
}

// A start on a sized device fails, and leaves the size, no swap and no start within the limit.
func TestZramThatAFailedStartLeftIsMadeAgain(t *testing.T) {
	t.Parallel()
	h := settled(64)
	h.state(setupUnit, effect.UnitState{Failed: true})
	h.swapoff()
	h.limited = true
	remade(t, h)
	if want := []string{"reset-failed " + setupUnit, "start " + setupUnit, "start " + swapUnit}; !slices.Equal(h.u.Calls, want) {
		t.Errorf("units' calls = %q, want %q", h.u.Calls, want)
	}
}

func TestZramResetGivesUpOnADeviceHeldOpen(t *testing.T) {
	t.Parallel()
	h := settled(16384)
	h.held = 2 * resetTries
	_, err := apply(t, h, new(64))
	want := "/dev/zram0 is not reset after 50 tries, with no line of /proc/swaps, " +
		setupUnit + " inactive and " + swapUnit + " inactive: device or resource busy"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("apply = %v, want %q", err, want)
	}
	if got := len(rootCalls(h)); got != resetTries || len(h.waits) != resetTries-1 {
		t.Errorf("%d resets and %d waits, want %d and %d", got, len(h.waits), resetTries, resetTries-1)
	}
	if slices.Contains(h.u.Calls, "start "+setupUnit) {
		t.Errorf("units' calls = %q, want no start on a device that kept its size", h.u.Calls)
	}
}

// The error names what may hold the device: its swap, and its units' states.
func TestZramResetNamesTheSwapThatHoldsTheDevice(t *testing.T) {
	t.Parallel()
	h := settled(16384)
	h.u.States = map[string]effect.UnitState{swapUnit: {Active: true}}
	h.stuck = true
	_, err := apply(t, h, new(64))
	want := `with /proc/swaps line "/dev/zram0 partition 16777212 0 100", ` +
		setupUnit + " inactive and " + swapUnit + " active: device or resource busy"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("apply = %v, want %q", err, want)
	}
}

// The unit stops after the drop-in is loaded, as udev may hold the device open then too. The
// reload that drops the device's units comes last.
func TestZramAtSizeZeroGoes(t *testing.T) {
	t.Parallel()
	h := packaged(16384)
	h.held = 1
	if _, err := apply(t, h, new(0)); err != nil {
		t.Fatal(err)
	}
	if want := []string{"daemon-reload", "stop " + setupUnit, "daemon-reload"}; !slices.Equal(h.u.Calls, want) {
		t.Errorf("units' calls = %q, want %q", h.u.Calls, want)
	}
	if h.swapped() {
		t.Error("the swap is on, want none")
	}
	if got := string(h.m.Files[confPath]); strings.Contains(got, "[zram") {
		t.Errorf("the generator's config:\n%s\nwant no device", got)
	}
	if got, err := apply(t, h, new(0)); got != nil || err != nil {
		t.Errorf("a second plan = %q, %v, want none", got, err)
	}
}
