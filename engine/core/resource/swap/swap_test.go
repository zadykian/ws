package swap

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
)

const (
	meminfoText = "MemTotal:       16314752 kB\nMemAvailable:    8000000 kB\n"
	swapsHeader = "Filename Type Size Used Priority\n"
	rootFS      = "/dev/sda1 / ext4 defaults 0 1\n"
	zramSwap    = "/dev/zram0 partition 16777212 0 100\n"
	resetCall   = generator + " --reset-device zram0"
)

// zramMachine is a machine whose /proc/swaps lists swaps, with the RAM of meminfoText.
func zramMachine(swaps string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Files["/proc/swaps"] = []byte(swapsHeader + swaps)
	m.Files["/proc/meminfo"] = []byte(meminfoText)
	m.Files["/etc/fstab"] = []byte(rootFS)
	m.Root["/etc/fstab"] = effect.Attrs{Mode: 0o644}
	return m
}

// settle gives m and u the device of size MiB, set up and swapped to.
func settle(m *effecttest.Machine, u *effecttest.Units, size int64) {
	m.Files[confPath] = confText(size)
	m.Root[confPath] = effect.Attrs{Mode: 0o644}
	m.Files[sizePath] = fmt.Appendf(nil, "%d\n", size<<20)
	u.States = map[string]effect.UnitState{setupUnit: {Active: true}, swapUnit: {Active: true}}
}

// swapUnits are u whose stop of the setup unit swaps the device off first, as systemd's does.
type swapUnits struct {
	*effecttest.Units
	m *effecttest.Machine
}

func (u swapUnits) Stop(ctx context.Context, name string) error {
	if name == setupUnit {
		var kept []string
		for line := range strings.Lines(string(u.m.Files["/proc/swaps"])) {
			if !strings.HasPrefix(line, zramDev+" ") {
				kept = append(kept, line)
			}
		}
		u.m.Files["/proc/swaps"] = []byte(strings.Join(kept, ""))
	}
	return u.Units.Stop(ctx, name)
}

// apply plans the swap of size MiB, nil for the RAM's, applies it, and returns its headlines.
func apply(t *testing.T, m *effecttest.Machine, u *effecttest.Units, size *int) []string {
	g := resource.Group{Title: "Swap", Parts: []resource.Resource{Zram{M: m, U: swapUnits{u, m}, SizeMiB: size}}}
	p, err := g.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Apply(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range p.Changes {
		got = append(got, c.String())
	}
	return got
}

func TestZramOnANewMachine(t *testing.T) {
	m := zramMachine("/swap.img file 4194300 1024 -2\n/dev/sda2 partition 1000 0 -3\n")
	m.Files["/etc/fstab"] = []byte(rootFS + "/swap.img none swap sw 0 0\n#/old none swap sw 0 0\nUUID=ab-cd none swap sw\n")
	m.Files["/swap.img"], m.Root["/swap.img"] = nil, effect.Attrs{Mode: 0o600}
	for _, c := range []string{"swapoff -- /swap.img", "swapoff -- /dev/sda2"} {
		m.Results[c] = effecttest.Result{}
	}
	u := &effecttest.Units{}
	apply(t, m, u, nil)
	// The RAM, 15932 MiB, rounded up to a whole GiB.
	if got := string(m.Files[confPath]); !strings.HasSuffix(got, "[zram0]\nzram-size = 16384\n") {
		t.Errorf("the generator's config:\n%s", got)
	}
	if want := []string{"daemon-reload", "start " + setupUnit, "start " + swapUnit}; !slices.Equal(u.Calls, want) {
		t.Errorf("units' calls = %q, want %q", u.Calls, want)
	}
	var root []string
	for _, c := range m.Calls {
		if strings.HasPrefix(c, "root swapoff") || strings.HasPrefix(c, "root rm -rf") {
			root = append(root, c)
		}
	}
	if want := []string{"root swapoff -- /swap.img", "root swapoff -- /dev/sda2", "root rm -rf -- /swap.img"}; !slices.Equal(root, want) {
		t.Errorf("root's calls = %q, want %q: zram on first, then the others off, and no device removed", root, want)
	}
	if got := string(m.Files["/etc/fstab"]); got != rootFS+"#/old none swap sw 0 0\n" {
		t.Errorf("fstab = %q, want no swap line but the comment", got)
	}
}

func TestZramSettled(t *testing.T) {
	m, u := zramMachine(zramSwap), &effecttest.Units{}
	settle(m, u, 16384)
	if got := apply(t, m, u, nil); got != nil {
		t.Errorf("plan = %q, want none", got)
	}
}

// resets are root's resets of the device among m's calls.
func resets(m *effecttest.Machine) int {
	var n int
	for _, c := range m.Calls {
		if c == "root "+resetCall {
			n++
		}
	}
	return n
}

// No restart: the unit stops, ws resets the device, and the unit and the swap start.
func TestZramOfAnotherSizeIsMadeAgain(t *testing.T) {
	m, u := zramMachine(zramSwap), &effecttest.Units{}
	settle(m, u, 16384)
	m.Results[resetCall] = effecttest.Result{}
	if got, want := apply(t, m, u, new(64)), "make /dev/zram0 again"; !slices.Contains(got, want) {
		t.Errorf("plan = %q, want %q in it", got, want)
	}
	if want := []string{"daemon-reload", "stop " + setupUnit, "start " + setupUnit, "start " + swapUnit}; !slices.Equal(u.Calls, want) {
		t.Errorf("units' calls = %q, want %q", u.Calls, want)
	}
	if got := resets(m); got != 1 {
		t.Errorf("%d resets, want 1", got)
	}
	if got := string(m.Files[confPath]); !strings.HasSuffix(got, "zram-size = 64\n") {
		t.Errorf("the generator's config:\n%s", got)
	}
	if slices.Contains(m.Calls, "root swapoff -- "+zramDev) {
		t.Errorf("root's calls = %q, want no swapoff of a device that the stop swapped off", m.Calls)
	}
}

// GitHub's AWS runners boot with a swap on the device that no unit owns, so no stop swaps it off.
func TestZramThatNoUnitOwnsIsSwappedOffThenMadeAgain(t *testing.T) {
	m, u := zramMachine("/dev/zram0 partition 3145724 0 -1\n"), &effecttest.Units{}
	settle(m, u, 3072)
	u.States = nil
	m.Results["swapoff -- "+zramDev] = effecttest.Result{}
	m.Results[resetCall] = effecttest.Result{}
	apply(t, m, u, new(64))
	var root []string
	for _, c := range m.Calls {
		if strings.HasPrefix(c, "root swapoff") || c == "root "+resetCall {
			root = append(root, c)
		}
	}
	if want := []string{"root swapoff -- " + zramDev, "root " + resetCall}; !slices.Equal(root, want) {
		t.Errorf("root's calls = %q, want %q", root, want)
	}
	if want := []string{"daemon-reload", "start " + setupUnit, "start " + swapUnit}; !slices.Equal(u.Calls, want) {
		t.Errorf("units' calls = %q, want %q", u.Calls, want)
	}
}

// A restart that failed leaves the unit failed, the device at its size and no swap on it.
func TestZramThatAFailedRestartLeftIsMadeAgain(t *testing.T) {
	m, u := zramMachine(""), &effecttest.Units{}
	settle(m, u, 64)
	u.States = map[string]effect.UnitState{setupUnit: {Failed: true}}
	m.Results[resetCall] = effecttest.Result{}
	apply(t, m, u, new(64))
	if want := []string{"start " + setupUnit, "start " + swapUnit}; !slices.Equal(u.Calls, want) {
		t.Errorf("units' calls = %q, want %q: no stop of a unit that does not run", u.Calls, want)
	}
	if got := resets(m); got != 1 {
		t.Errorf("%d resets, want 1", got)
	}
}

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

// The device stops before the reload, which drops its units.
func TestZramAtSizeZeroGoes(t *testing.T) {
	m, u := zramMachine(zramSwap), &effecttest.Units{}
	settle(m, u, 16384)
	apply(t, m, u, new(0))
	if want := []string{"stop " + setupUnit, "daemon-reload"}; !slices.Equal(u.Calls, want) {
		t.Errorf("units' calls = %q, want %q", u.Calls, want)
	}
	if got := string(m.Files[confPath]); strings.Contains(got, "[zram") {
		t.Errorf("the generator's config:\n%s\nwant no device", got)
	}
}

func TestZramRefusesASwapoffThatMemoryLacks(t *testing.T) {
	m, u := zramMachine("/swap.img file 4194300 8000000 -2\n"), &effecttest.Units{}
	z := Zram{M: m, U: u, SizeMiB: new(64)}
	if _, err := z.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "swapping off /swap.img brings back 7812 MiB") {
		t.Errorf("plan = %v, want the swapoff refused", err)
	}
	if len(u.Calls) != 0 || slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "root ") }) {
		t.Errorf("calls %q, %q: want nothing changed", u.Calls, m.Calls)
	}
}

func TestZramReadsTheDevicesSize(t *testing.T) {
	m := zramMachine("")
	if st, err := read(m, new(64)); err != nil || st.DiskBytes != 0 {
		t.Errorf("with no device: %d bytes, %v, want 0", st.DiskBytes, err)
	}
	m.Files[sizePath] = []byte("67108864\n")
	if st, err := read(m, new(64)); err != nil || st.DiskBytes != 64<<20 {
		t.Errorf("a device of 64 MiB: %d bytes, %v", st.DiskBytes, err)
	}
	m.Files[sizePath] = []byte("none\n")
	if _, err := read(m, new(64)); err == nil || !strings.Contains(err.Error(), sizePath) {
		t.Errorf("a size that is no number: %v, want the file named", err)
	}
}

func TestZramRefusesANegativeSize(t *testing.T) {
	m := zramMachine("")
	if _, err := (Zram{M: m, U: &effecttest.Units{}, SizeMiB: new(-1)}).Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "-1 MiB") {
		t.Errorf("plan = %v, want the size refused", err)
	}
}
