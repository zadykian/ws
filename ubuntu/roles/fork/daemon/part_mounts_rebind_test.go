package daemon

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// A stopped ancestor's start after the mount binds the mount, and takes the device no second time.
func TestAStartAfterTheMountKeepsTheDevice(t *testing.T) {
	all := tree3()
	all[0].Status = "Stopped"
	m, part := devicesHost(t, all)
	if err := part.Created(t.Context(), Fork{Name: "a-2", ID: 900007, Parent: "a"}); err != nil {
		t.Fatal(err)
	}
	all[0].Status, all[0].LastUsed = "Running", laterAt
	all[0].Devices["fork-7"] = shown("a-2")
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, all...)}
	m.Calls = nil
	if err := part.InstanceStarted(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	if got := devicesOf(m.Calls); len(got) != 0 {
		t.Errorf("devices = %q, want none", got)
	}
}

// After a boot Incus started a before the service mounted a-2: the device goes and comes back,
// so that a binds the mount. A mount that the service holds keeps every device.
func TestReconcileRebindsAfterABoot(t *testing.T) {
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
	m.Files[mountinfo] = []byte(mountLineOf("a-1", "ro") +
		mountLineOf("a-2", "ro") + mountLineOf("a-2-1", "ro"))
	m.Calls = nil
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got := devicesOf(m.Calls); len(got) != 0 {
		t.Errorf("devices of a second reconcile = %q, want none", got)
	}
}

func TestReconcileKeepsAHeldMountsDevices(t *testing.T) {
	all := tree3()[:3]
	all[0].Devices = map[string]map[string]string{"fork-3": shown("a-1"), "fork-7": shown("a-2")}
	all[2].Devices = map[string]map[string]string{}
	m, part := devicesHost(t, all)
	m.Files[mountinfo] = []byte(mountLineOf("a-1", "ro") +
		mountLineOf("a-2", "ro"))
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got := devicesOf(m.Calls); len(got) != 0 {
		t.Errorf("devices = %q, want none", got)
	}
}

// Reconcile adds a missing device, and drops one of a fork that is gone, as at a removal that the
// service missed, and one that a copy took.
func TestReconcileAddsAMissingDeviceAndDropsAGoneOne(t *testing.T) {
	all := tree3()[:3]
	all[0].Devices = map[string]map[string]string{"fork-3": shown("a-1"), "fork-11": shown("a-9")}
	m, part := devicesHost(t, all)
	m.Files[mountinfo] = []byte(mountLineOf("a-1", "ro") +
		mountLineOf("a-2", "ro"))
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	want := []string{addDevice("a", "a-2", 900007), removeDevice("a", 900011), removeDevice("a-2", 900003)}
	if got := devicesOf(m.Calls); !slices.Equal(got, want) {
		t.Errorf("devices = %q, want %q", got, want)
	}
}

func TestAncestorStartedBeforeItsMountTakesItAgain(t *testing.T) {
	all := tree3()[:3]
	all[2].Devices = map[string]map[string]string{}
	m, part := devicesHost(t, all)
	if err := part.Created(t.Context(), Fork{Name: "a-2", ID: 900007, Parent: "a"}); err != nil {
		t.Fatal(err)
	}
	all[0].Devices["fork-7"] = shown("a-2")
	all[0].LastUsed = mountAt.Add(-30 * time.Second)
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, all...)}
	m.Calls = nil
	if err := part.InstanceStarted(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	if got, want := devicesOf(m.Calls), []string{removeDevice("a", 900007), addDevice("a", "a-2", 900007)}; !slices.Equal(got, want) {
		t.Errorf("devices = %q, want %q", got, want)
	}
}

func TestAncestorStartedAfterItKeepsIt(t *testing.T) {
	all := tree3()[:3]
	all[2].Devices = map[string]map[string]string{}
	m, part := devicesHost(t, all)
	if err := part.Created(t.Context(), Fork{Name: "a-2", ID: 900007, Parent: "a"}); err != nil {
		t.Fatal(err)
	}
	all[0].Devices["fork-7"] = shown("a-2")
	all[0].LastUsed = laterAt
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, all...)}
	m.Calls = nil
	if err := part.InstanceStarted(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	if got := devicesOf(m.Calls); len(got) != 0 {
		t.Errorf("devices = %q, want none", got)
	}
}

// Incus's start of a listed guest, which runs no Started hook, runs InstanceStarted.
func TestAGuestsStartRunsInstanceStarted(t *testing.T) {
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
