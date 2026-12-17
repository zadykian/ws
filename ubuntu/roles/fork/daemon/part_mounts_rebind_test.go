package daemon

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// Incus binds a disk as an instance starts, with no mount of the fork on the host: a shows the
// host's empty directory. So a's device goes and comes back over the mount.
func TestAStartThatShowsNoRootTakesTheDeviceAgain(t *testing.T) {
	t.Parallel()
	all := tree3()[:3]
	all[0].Devices["fork-7"] = shown("a-2")
	all[2].Devices = map[string]map[string]string{}
	m, part := devicesHost(t, all)
	aShows(m, "a-1")
	if err := part.InstanceStarted(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	if got, want := devicesOf(m.Calls), []string{removeDevice("a", 900007), addDevice("a", "a-2", 900007)}; !slices.Equal(got, want) {
		t.Errorf("devices = %q, want %q", got, want)
	}
	add := called(m.Calls, addDevice("a", "a-2", 900007))
	if add < called(m.Calls, bindA2) || add > called(m.Calls, umountA2) {
		t.Errorf("calls = %q, want the device added between a-2's bind and its umount", m.Calls)
	}
}

// An instance that shows the root of each fork below it keeps its devices, and the host mounts
// none.
func TestAStartThatShowsTheRootsKeepsTheDevices(t *testing.T) {
	t.Parallel()
	all := tree3()[:3]
	all[0].Devices["fork-7"] = shown("a-2")
	m, part := devicesHost(t, all)
	aShows(m, "a-1", "a-2")
	if err := part.InstanceStarted(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	if got := append(devicesOf(m.Calls), runs(m.Calls)...); len(got) != 0 {
		t.Errorf("calls = %q, want no device and no mount", got)
	}
}

// An instance that stopped since Incus listed it holds no mounts to read, and keeps its devices.
func TestAnInstanceGoneSinceTheListKeepsItsDevices(t *testing.T) {
	t.Parallel()
	all := tree3()[:3]
	all[0].Devices["fork-7"] = shown("a-2")
	m, part := devicesHost(t, all)
	delete(m.Files, "/proc/4242/mountinfo")
	if err := part.InstanceStarted(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	if got := devicesOf(m.Calls); len(got) != 0 {
		t.Errorf("devices = %q, want none", got)
	}
}

// After a boot Incus started a with no mount on the host: each device of a goes and comes back,
// so that a binds the mount. Once a shows each root, a reconcile changes none.
func TestReconcileRebindsAfterABoot(t *testing.T) {
	t.Parallel()
	all := tree3()
	all[0].Devices = map[string]map[string]string{"fork-3": shown("a-1"), "fork-7": shown("a-2"), "fork-9": shown("a-2-1")}
	all[2].Devices = map[string]map[string]string{"fork-9": shown("a-2-1")}
	m, part := devicesHost(t, all)
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	want := []string{removeDevice("a", 900003), addDevice("a", "a-1", 900003), removeDevice("a", 900007), addDevice("a", "a-2", 900007),
		removeDevice("a", 900009), addDevice("a", "a-2-1", 900009)}
	if got := devicesOf(m.Calls); !slices.Equal(got, want) {
		t.Errorf("devices = %q, want %q: a-2 is stopped, so it takes none again", got, want)
	}
	aShows(m, "a-1", "a-2", "a-2-1")
	m.Calls = nil
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got := append(devicesOf(m.Calls), runs(m.Calls)...); len(got) != 0 {
		t.Errorf("calls of a second reconcile = %q, want no device and no mount", got)
	}
}

// Reconcile adds a missing device, and drops one of a fork that is gone, as at a removal that the
// service missed, and one that a copy took.
func TestReconcileAddsAMissingDeviceAndDropsAGoneOne(t *testing.T) {
	t.Parallel()
	all := tree3()[:3]
	all[0].Devices = map[string]map[string]string{"fork-3": shown("a-1"), "fork-11": shown("a-9")}
	m, part := devicesHost(t, all)
	aShows(m, "a-1")
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	want := []string{addDevice("a", "a-2", 900007), removeDevice("a", 900011), removeDevice("a-2", 900003)}
	if got := devicesOf(m.Calls); !slices.Equal(got, want) {
		t.Errorf("devices = %q, want %q", got, want)
	}
}

// A start that the service makes shows the roots of the fork's forks before it returns, so the
// exec's command finds them. A failed rebind fails no start, as the start's event tries again.
func TestAServiceStartShowsTheForksRoots(t *testing.T) {
	t.Parallel()
	all := tree3()
	all[2].Status, all[2].State.PID = "Running", 4343
	all[2].Devices = map[string]map[string]string{"fork-9": shown("a-2-1")}
	m, part := devicesHost(t, all)
	m.Files["/proc/4343/mountinfo"] = []byte{}
	started := func() error {
		return runHooks(t.Context(), []Part{part}, func(p Part) func(context.Context, Fork) error { return p.Started }, false, forkOf)
	}
	if err := started(); err != nil {
		t.Fatal(err)
	}
	if got, want := devicesOf(m.Calls), []string{removeDevice("a-2", 900009), addDevice("a-2", "a-2-1", 900009)}; !slices.Equal(got, want) {
		t.Errorf("devices = %q, want %q", got, want)
	}
	m.Results[strings.TrimPrefix(removeDevice("a-2", 900009), "run ")] = effecttest.Result{Err: errors.New("exit status 1")}
	if err := started(); err != nil {
		t.Errorf("Started = %v, want the rebind's failure logged alone", err)
	}
}

// Incus's start of a listed guest, which runs no Started hook, runs InstanceStarted.
func TestAGuestsStartRunsInstanceStarted(t *testing.T) {
	t.Parallel()
	svc, _, _ := eventHost(t)
	var seen []string
	svc.Parts = append(svc.Parts, Part{Name: "seen", InstanceStarted: func(_ context.Context, name string) error {
		seen = append(seen, name)
		return nil
	}})
	svc.event(t.Context(), eventLine("instance-started", "a"))
	if !slices.Equal(seen, []string{"a"}) {
		t.Errorf("InstanceStarted ran for %q, want a", seen)
	}
}

// A guest writes its own table of mounts, so a pass reads it once, whatever the forks below it.
func TestAPassReadsAGuestsMountsOnce(t *testing.T) {
	t.Parallel()
	all := tree3()
	all[0].Devices = map[string]map[string]string{"fork-3": shown("a-1"), "fork-7": shown("a-2"), "fork-9": shown("a-2-1")}
	m, part := devicesHost(t, all)
	aShows(m, "a-1", "a-2", "a-2-1")
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if err := part.InstanceStarted(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	reads := 0
	for _, c := range m.Calls {
		if strings.HasSuffix(c, " /proc/4242/mountinfo") {
			reads++
		}
	}
	if reads != 2 {
		t.Errorf("reads of a's mounts = %d, want one a pass", reads)
	}
}

// A table past the cap fails the pass for its guest, named, which then takes no device again.
func TestAGuestsMountsPastTheCapFail(t *testing.T) {
	t.Parallel()
	all := tree3()[:3]
	all[0].Devices["fork-7"] = shown("a-2")
	m, part := devicesHost(t, all)
	m.Files["/proc/4242/mountinfo"] = []byte(strings.Repeat("x", effect.HomeFileMax+1))
	err := part.InstanceStarted(t.Context(), "a")
	if !errors.Is(err, effect.ErrTooLarge) || !strings.Contains(err.Error(), "the mounts of a:") {
		t.Errorf("InstanceStarted = %v, want a's mounts too large", err)
	}
	if got := devicesOf(m.Calls); len(got) != 0 {
		t.Errorf("devices = %q, want none", got)
	}
}
