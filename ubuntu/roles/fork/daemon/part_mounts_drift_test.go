package daemon

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// A host run's edit of a from an older read dropped a-2's device, and gave a-2 back a copy's. A
// reload's check names both, and once they are in line, none.
func TestReloadCheckNamesTheDevicesOutOfLine(t *testing.T) {
	svc, m, _ := lifecycleHost(t)
	all := tree3()[:3]
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, all...)}
	svc.Parts = []Part{mountsPart(svc)}
	reply, err := svc.Reload(t.Context(), true)
	if want := []string{"a lacks fork-7", "a-2 holds fork-3"}; err != nil || !slices.Equal(reply.Drift, want) {
		t.Errorf("Reload = %q, %v, want %q", reply.Drift, err, want)
	}
	all[0].Devices["fork-7"] = shown("a-2")
	delete(all[2].Devices, "fork-3")
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, all...)}
	svc.reader.Invalidate()
	if reply, err := svc.Reload(t.Context(), true); err != nil || len(reply.Drift) != 0 {
		t.Errorf("Reload = %q, %v, want no drift", reply.Drift, err)
	}
}

// A reconcile between a-2's Removing and Incus's delete gives a no device of a-2 again.
func TestReconcileAddsNoDeviceOfAForkWhoseRemovalIsInFlight(t *testing.T) {
	m, part := devicesHost(t, tree3()[:3])
	m.Files[mountinfo] = []byte(mountLineOf("a-1", "ro") + mountLineOf("a-2", "ro"))
	if err := part.Removing(t.Context(), Fork{Name: "a-2", ID: 900007, Parent: "a"}); err != nil {
		t.Fatal(err)
	}
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got := devicesOf(m.Calls); slices.Contains(got, addDevice("a", "a-2", 900007)) {
		t.Errorf("devices = %q, want no add of a-2's while it goes", got)
	}
}

// An instance outside ws, which holds no id, keeps a device of the prefix.
func TestAStrayOutsideWsStays(t *testing.T) {
	lab := Instance{Name: "lab", Status: "Running", Devices: map[string]map[string]string{"fork-1": {"type": "disk", "path": "/srv"}}}
	m, part := devicesHost(t, append(tree3()[:3], lab))
	m.Files[mountinfo] = []byte(mountLineOf("a-1", "ro") + mountLineOf("a-2", "ro"))
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got := devicesOf(m.Calls); slices.ContainsFunc(got, func(c string) bool { return strings.Contains(c, " lab ") }) {
		t.Errorf("devices = %q, want none of lab's", got)
	}
}

// a's device of the gone a-9 does not go, so a-9's directory stays: a stopped a's start would fail
// on its missing source.
func TestReconcileKeepsTheDirectoryWhereADeviceStays(t *testing.T) {
	all := tree3()[:3]
	all[0].Devices["fork-11"] = shown("a-9")
	m, part := devicesHost(t, all)
	m.Results[strings.TrimPrefix(removeDevice("a", 900011), "run ")] = effecttest.Result{Err: errors.New("exit status 1")}
	m.Files[mountinfo] = []byte(mountLineOf("a-1", "ro") + mountLineOf("a-2", "ro"))
	m.Dirs[forksDir], m.Dirs["/var/lib/ws/forks/a-9"] = 0o700, 0o755
	if err := part.Reconcile(t.Context(), nil); err == nil {
		t.Error("Reconcile passed, want the device's failure")
	}
	if got := runs(m.Calls); slices.Contains(got, "run rmdir -- /var/lib/ws/forks/a-9") {
		t.Errorf("runs = %q, want a-9's directory kept", got)
	}
}
