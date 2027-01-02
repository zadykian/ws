package daemon

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
)

// aPID is the PID of a's init on the host.
const aPID = 4242

// aShows gives a's init the mounts of a running instance that shows the root of each named fork,
// and of no other.
func aShows(m *effecttest.Machine, names ...string) {
	var lines strings.Builder
	for _, name := range names {
		fmt.Fprintf(&lines, "812 700 0:123 /rootfs /forks/%s ro,relatime shared:9 - zfs ws/containers/%s rw,xattr,posixacl\n", name, name)
	}
	m.Files[fmt.Sprintf("/proc/%d/mountinfo", aPID)] = []byte(lines.String())
}

// addDevice is the call that gives anc the device of the fork name, whose id is id.
func addDevice(anc, name string, id int) string {
	return fmt.Sprintf("run incus config device add %s fork-%d disk path=/forks/%s readonly=true shift=true source=/var/lib/ws/forks/%s/rootfs",
		anc, id-handles.IDBase, name, name)
}

// removeDevice is the call that takes the device of the fork whose id is id from the instance.
func removeDevice(instance string, id int) string {
	return fmt.Sprintf("run incus config device remove %s fork-%d", instance, id-handles.IDBase)
}

func devicesOf(calls []string) []string {
	var out []string
	for _, c := range calls {
		if strings.HasPrefix(c, "run incus config device ") {
			out = append(out, c)
		}
	}
	return out
}

// shown is a device of the fork name in an ancestor, as Incus lists it.
func shown(name string) map[string]string { return maps.Clone(deviceKeys(name)) }

// tree3 is a, which runs, its forks a-1 and a-2, and a-2's fork a-2-1, each born and stopped.
// a-2 holds a-1's device and the handle fork, as the copy took them.
func tree3() []Instance {
	a := guestA()
	a.Devices = map[string]map[string]string{"fork-3": shown("a-1")}
	fork := func(name, parent string, id int) Instance {
		return Instance{Name: name, Status: "Stopped", Devices: map[string]map[string]string{},
			Config: map[string]string{KeyID: fmt.Sprint(id), KeyParent: parent, KeyBorn: "2026-12-05T08:00:00Z"}}
	}
	a1, a2, a21 := fork("a-1", "a", 900003), fork("a-2", "a", 900007), fork("a-2-1", "a-2", 900009)
	a2.Devices["fork-3"], a2.Devices["fork"] = shown("a-1"), map[string]string{"type": "proxy"}
	return []Instance{a, a1, a2, a21}
}

// devicesHost is a service whose one part is the mounts', over the instances. a shows no root.
func devicesHost(t *testing.T, all []Instance) (*effecttest.Machine, Part) {
	svc, m, _ := lifecycleHost(t)
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, all...)}
	initAt(m.Machine, "a", aPID)
	aShows(m.Machine)
	mountResults(m.Machine, "a-1", 900003, "a", "a-2")
	mountResults(m.Machine, "a-2", 900007, "a", "a-2-1")
	mountResults(m.Machine, "a-2-1", 900009, "a-2", "a")
	mountResults(m.Machine, "a-9", 900011, "a")
	part := mountsPart(svc)
	svc.Parts = []Part{part}
	return m.Machine, part
}

// A fork at depth 2 shows in its parent and in the root, each read-only, shifted, at /forks/NAME.
func TestCreatedAddsADeviceToEachAncestor(t *testing.T) {
	t.Parallel()
	m, part := devicesHost(t, tree3())
	if err := part.Created(t.Context(), Fork{Name: "a-2-1", ID: 900009, Parent: "a-2"}); err != nil {
		t.Fatal(err)
	}
	if got, want := devicesOf(m.Calls), []string{addDevice("a-2", "a-2-1", 900009), addDevice("a", "a-2-1", 900009)}; !slices.Equal(got, want) {
		t.Errorf("devices = %q, want %q", got, want)
	}
}

func TestNoSiblingAndNoChildGetsTheDevice(t *testing.T) {
	t.Parallel()
	all := tree3()
	all[2].Devices = map[string]map[string]string{}
	m, part := devicesHost(t, all)
	if err := part.Created(t.Context(), Fork{Name: "a-2", ID: 900007, Parent: "a"}); err != nil {
		t.Fatal(err)
	}
	if got, want := devicesOf(m.Calls), []string{addDevice("a", "a-2", 900007)}; !slices.Equal(got, want) {
		t.Errorf("devices = %q, want %q", got, want)
	}
}

// The copy takes the parent's devices, a sibling's root among them, which the fork drops before
// its mount. The handle device fork stays.
func TestCreatedDropsTheCopiedForkDevices(t *testing.T) {
	t.Parallel()
	m, part := devicesHost(t, tree3())
	if err := part.Created(t.Context(), Fork{Name: "a-2", ID: 900007, Parent: "a"}); err != nil {
		t.Fatal(err)
	}
	got := devicesOf(m.Calls)
	if len(got) == 0 || got[0] != removeDevice("a-2", 900003) || called(m.Calls, "run mount") < called(m.Calls, removeDevice("a-2", 900003)) {
		t.Errorf("calls = %q, want a-2's fork-3 removed before the mount", m.Calls)
	}
	if slices.Contains(got, "run incus config device remove a-2 fork") {
		t.Errorf("devices = %q, want the handle kept", got)
	}
}

// A stopped ancestor takes the device in its config, by the same add as a running one.
func TestStoppedAncestorTakesTheDeviceInItsConfig(t *testing.T) {
	t.Parallel()
	all := tree3()
	all[0].Status = "Stopped"
	m, part := devicesHost(t, all)
	if err := part.Created(t.Context(), Fork{Name: "a-2", ID: 900007, Parent: "a"}); err != nil {
		t.Fatal(err)
	}
	if got := devicesOf(m.Calls); !slices.Equal(got, []string{removeDevice("a-2", 900003), addDevice("a", "a-2", 900007)}) {
		t.Errorf("devices = %q, want a-2's copied device out and one add to a", got)
	}
}

func TestRemovingTakesDevicesBeforeTheMount(t *testing.T) {
	t.Parallel()
	all := tree3()
	all[0].Devices["fork-7"] = shown("a-2")
	m, part := devicesHost(t, all)
	m.Files[mountinfo] = []byte(mountLineOf("a-2", "ro"))
	if err := part.Removing(t.Context(), Fork{Name: "a-2", ID: 900007, Parent: "a"}); err != nil {
		t.Fatal(err)
	}
	rm, um := called(m.Calls, removeDevice("a", 900007)), called(m.Calls, "run umount /var/lib/ws/forks/a-2")
	if rm < 0 || um < rm || slices.Contains(m.Calls, removeDevice("a", 900003)) {
		t.Errorf("calls = %q, want a's fork-7 removed, then the umount, and fork-3 kept", m.Calls)
	}
}

// The device shows the fork's root alone: the Docker volume is a dataset of its own.
func TestDockerVolumeIsNotShown(t *testing.T) {
	t.Parallel()
	keys := deviceKeys("a-2")
	for _, v := range keys {
		if strings.Contains(v, handles.DockerVolume("a-2")) || strings.Contains(v, "docker") {
			t.Errorf("device = %v, want nothing of the Docker volume", keys)
		}
	}
	if keys["source"] != "/var/lib/ws/forks/a-2/rootfs" || keys["path"] != "/forks/a-2" {
		t.Errorf("device = %v, want the root of the mount at /forks/a-2", keys)
	}
}
