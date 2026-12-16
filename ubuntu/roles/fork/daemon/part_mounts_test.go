package daemon

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const (
	mountA2  = "run mount -t zfs ws/containers/a-2 /var/lib/ws/forks/a-2"
	bindA2   = "run mount -o remount,bind,ro,nosuid,nodev /var/lib/ws/forks/a-2"
	umountA2 = "run umount /var/lib/ws/forks/a-2"
)

// mountResults gives the machine an empty mountinfo, the pool's zpool ws, and the answers of the
// mount and the removal of name's. Each ancestor's device of it adds and goes too.
func mountResults(m *effecttest.Machine, name string, id int, ancestors ...string) {
	m.Files[mountinfo] = []byte{}
	m.Results["incus storage get ws zfs.pool_name"] = effecttest.Result{Out: []byte("ws\n")}
	dir := mountDir(name)
	for _, line := range []string{"mount -t zfs ws/containers/" + name + " " + dir, "mount -o remount,bind,ro,nosuid,nodev " + dir,
		"umount " + dir, "rmdir -- " + dir + "/rootfs", "rmdir -- " + dir} {
		m.Results[line] = effecttest.Result{}
	}
	for _, anc := range ancestors {
		m.Results[strings.TrimPrefix(addDevice(anc, name, id), "run ")] = effecttest.Result{}
		m.Results[strings.TrimPrefix(removeDevice(anc, id), "run ")] = effecttest.Result{}
	}
}

// mountLineOf is mountinfo's line of the mount of the fork's dataset at its directory, with the
// mount's own options.
func mountLineOf(name, options string) string {
	return "1234 25 0:123 / " + mountDir(name) + " " + options + " shared:500 - zfs ws/containers/" + name + " rw,xattr,posixacl\n"
}

// bornA2 is a's fork a-2, stopped and born.
func bornA2() Instance {
	return Instance{Name: "a-2", Status: "Stopped", Config: map[string]string{KeyID: "900007", KeyParent: "a", KeyBorn: "2026-12-05T10:00:00Z"}}
}

// mountsHost is a service whose one part is the mounts', where Incus holds a, which runs with no
// device, and its fork a-2.
func mountsHost(t *testing.T) (*effecttest.Machine, Part) {
	svc, m, _ := lifecycleHost(t)
	a := guestA()
	a.State.PID = aPID
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, a, bornA2())}
	mountResults(m.Machine, "a-2", 900007, "a")
	aShows(m.Machine)
	part := mountsPart(svc)
	svc.Parts = []Part{part}
	return m.Machine, part
}

// runs returns the calls that ran a command on the host's mounts, in order.
func runs(calls []string) []string {
	var out []string
	for _, c := range calls {
		if strings.HasPrefix(c, "run ") && !strings.HasPrefix(c, "run incus ") {
			out = append(out, c)
		}
	}
	return out
}

// The mount lasts while a takes the device, and no longer: Incus's next mount of the fork's
// volume would take it down.
func TestCreatedMountsTheDatasetRwThenTheBindRo(t *testing.T) {
	t.Parallel()
	m, part := mountsHost(t)
	if err := part.Created(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if got, want := runs(m.Calls), []string{mountA2, bindA2, umountA2}; !slices.Equal(got, want) {
		t.Errorf("runs = %q, want %q", got, want)
	}
	if add := called(m.Calls, addDevice("a", "a-2", 900007)); add < called(m.Calls, bindA2) || add > called(m.Calls, umountA2) {
		t.Errorf("calls = %q, want a's device added between the bind and the umount", m.Calls)
	}
	for dir, mode := range map[string]uint32{forksDir: 0o700, "/var/lib/ws/forks/a-2": 0o755, "/var/lib/ws/forks/a-2/rootfs": 0o755} {
		if got, ok := m.Dirs[dir]; !ok || uint32(got) != mode {
			t.Errorf("directory %s = %o (%v), want %o", dir, got, ok, mode)
		}
	}
}

// A mount that mountinfo shows read-only stayed from a run that ended under it: it mounts no
// second time, and goes as any other.
func TestMountIsReadFromMountinfo(t *testing.T) {
	t.Parallel()
	m, part := mountsHost(t)
	m.Files[mountinfo] = []byte(mountLineOf("a-5", "rw") + mountLineOf("a-2", "ro,relatime"))
	if err := part.Created(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if got, want := runs(m.Calls), []string{umountA2}; !slices.Equal(got, want) {
		t.Errorf("runs = %q, want %q", got, want)
	}
}

// A mount that stayed read-write, as where the service stopped between the two, takes the bind
// alone.
func TestARwMountTakesTheBindAlone(t *testing.T) {
	t.Parallel()
	m, part := mountsHost(t)
	m.Files[mountinfo] = []byte(mountLineOf("a-2", "rw,relatime"))
	if err := part.Created(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if got, want := runs(m.Calls), []string{bindA2, umountA2}; !slices.Equal(got, want) {
		t.Errorf("runs = %q, want %q", got, want)
	}
}

// A bind that fails leaves no read-write mount behind, and a takes no device of it.
func TestAFailedBindUnmounts(t *testing.T) {
	t.Parallel()
	m, part := mountsHost(t)
	m.Results["mount -o remount,bind,ro,nosuid,nodev /var/lib/ws/forks/a-2"] = effecttest.Result{Err: errors.New("exit status 32")}
	if err := part.Created(t.Context(), forkOf); err == nil {
		t.Fatal("Created passed, want the bind's failure")
	}
	if got, want := runs(m.Calls), []string{mountA2, bindA2, umountA2}; !slices.Equal(got, want) {
		t.Errorf("runs = %q, want %q", got, want)
	}
	if got := devicesOf(m.Calls); len(got) != 0 {
		t.Errorf("devices = %q, want none", got)
	}
}

// Incus took the mount down as a took the device, as at a-2's own start, so a may bind the empty
// rootfs. The umount then fails on a mount that is gone, and the root mounts and a takes it again.
func TestAMountThatIncusTookDownIsTakenAgain(t *testing.T) {
	t.Parallel()
	m, part := mountsHost(t)
	m.Results["umount /var/lib/ws/forks/a-2"] = effecttest.Result{Err: errors.New("exit status 32")}
	m.After = map[string]map[string]effecttest.Result{"umount /var/lib/ws/forks/a-2": {"umount /var/lib/ws/forks/a-2": {}}}
	if err := part.Created(t.Context(), forkOf); err != nil {
		t.Errorf("Created = %v, want no error", err)
	}
	if got, want := runs(m.Calls), []string{mountA2, bindA2, umountA2, mountA2, bindA2, umountA2}; !slices.Equal(got, want) {
		t.Errorf("runs = %q, want %q", got, want)
	}
	want := []string{addDevice("a", "a-2", 900007), removeDevice("a", 900007), addDevice("a", "a-2", 900007)}
	if got := devicesOf(m.Calls); !slices.Equal(got, want) {
		t.Errorf("devices = %q, want %q", got, want)
	}
	m.After, m.Results["umount /var/lib/ws/forks/a-2"] = nil, effecttest.Result{Err: errors.New("exit status 32")}
	if err := part.Created(t.Context(), forkOf); err == nil {
		t.Error("Created passed, want the failure of a mount that Incus took down at each try")
	}
	m.Files[mountinfo] = []byte(mountLineOf("a-2", "ro"))
	if err := part.Created(t.Context(), forkOf); err == nil {
		t.Error("Created passed, want the failure of the umount of a mount that stays")
	}
}

func TestRemovingUnmountsThenRemovesTheDirectory(t *testing.T) {
	t.Parallel()
	m, part := mountsHost(t)
	m.Files[mountinfo] = []byte(mountLineOf("a-2", "ro"))
	m.Dirs["/var/lib/ws/forks/a-2"], m.Dirs["/var/lib/ws/forks/a-2/rootfs"] = 0o755, 0o755
	if err := part.Removing(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	want := []string{umountA2, "run rmdir -- /var/lib/ws/forks/a-2/rootfs", "run rmdir -- /var/lib/ws/forks/a-2"}
	if got := runs(m.Calls); !slices.Equal(got, want) {
		t.Errorf("runs = %q, want %q", got, want)
	}
}

func TestRemovingAGoneMountIsNoError(t *testing.T) {
	t.Parallel()
	m, part := mountsHost(t)
	if err := part.Removing(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if got := runs(m.Calls); len(got) != 0 {
		t.Errorf("runs = %q, want none", got)
	}
}

// a lacks its device of a-2: reconcile adds it over the mount, and makes the directory again.
func TestReconcileAddsAMissingDeviceOverTheMount(t *testing.T) {
	t.Parallel()
	m, part := mountsHost(t)
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got, want := runs(m.Calls), []string{mountA2, bindA2, umountA2}; !slices.Equal(got, want) {
		t.Errorf("runs = %q, want %q", got, want)
	}
	if _, ok := m.Dirs["/var/lib/ws/forks/a-2/rootfs"]; !ok {
		t.Errorf("directories = %v, want a-2's rootfs, the device's source", m.Dirs)
	}
}

// a holds its device of a-2 and shows a-2's root: reconcile mounts nothing.
func TestReconcileMountsNothingWhereTheAncestorShowsTheRoot(t *testing.T) {
	t.Parallel()
	m, part := mountsHost(t)
	a := guestA()
	a.State.PID = aPID
	a.Devices["fork-7"] = shown("a-2")
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, a, bornA2())}
	aShows(m, "a-2")
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got := runs(m.Calls); len(got) != 0 {
		t.Errorf("runs = %q, want none", got)
	}
}

// A directory whose fork is gone, as one removed while the service was down, loses its mount and
// goes. One whose create is in flight, unborn, keeps both and takes no mount yet.
func TestReconcileRemovesTheDirectoryOfAGoneFork(t *testing.T) {
	t.Parallel()
	m, part := mountsHost(t)
	unborn := Instance{Name: "a-3", Status: "Stopped", Config: map[string]string{KeyID: "900008", KeyParent: "a"}}
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), unborn)}
	m.Files[mountinfo] = []byte(mountLineOf("a-2", "ro"))
	m.Dirs[forksDir], m.Dirs["/var/lib/ws/forks/a-2"], m.Dirs["/var/lib/ws/forks/a-3"] = 0o700, 0o755, 0o755
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got, want := runs(m.Calls), []string{umountA2, "run rmdir -- /var/lib/ws/forks/a-2"}; !slices.Equal(got, want) {
		t.Errorf("runs = %q, want %q", got, want)
	}
}

// A reconcile between a removal's Removing and Incus's delete mounts nothing again, so the delete
// meets no busy dataset. Once the removal ends, a fork that Incus kept shows in a again.
func TestReconcileMountsNoForkWhoseRemovalIsInFlight(t *testing.T) {
	t.Parallel()
	m, part := mountsHost(t)
	if err := part.Removing(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got := runs(m.Calls); len(got) != 0 {
		t.Errorf("runs = %q, want none while the removal is in flight", got)
	}
	if err := part.Removed(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got, want := runs(m.Calls), []string{mountA2, bindA2, umountA2}; !slices.Equal(got, want) {
		t.Errorf("runs = %q, want %q once the removal ended", got, want)
	}
}

// A mount that a crash left goes at the next reconcile: a's next start would bind it and find the
// root shown. One is read-only past a's add, one read-write where a stopped since.
func TestReconcileTakesDownAMountThatStayed(t *testing.T) {
	t.Parallel()
	for options, status := range map[string]string{"ro,nosuid,nodev,relatime": "Running", "rw,relatime": "Stopped"} {
		m, part := mountsHost(t)
		a := guestA()
		a.Status, a.State.PID = status, aPID
		a.Devices["fork-7"] = shown("a-2")
		m.Results[listCommand] = effecttest.Result{Out: instanceList(t, a, bornA2())}
		m.Files[mountinfo] = []byte(mountLineOf("a-2", options))
		aShows(m, "a-2")
		if err := part.Reconcile(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		if got, want := runs(m.Calls), []string{umountA2}; !slices.Equal(got, want) {
			t.Errorf("%s mount, a %s: runs = %q, want %q", options, status, got, want)
		}
	}
}
