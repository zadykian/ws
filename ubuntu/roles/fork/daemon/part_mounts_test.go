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

// mountsHost is a service whose one part is the mounts', where Incus holds a and its fork a-2,
// stopped and born.
func mountsHost(t *testing.T) (*effecttest.Machine, Part) {
	svc, m, _ := lifecycleHost(t)
	fork := Instance{Name: "a-2", Status: "Stopped", Config: map[string]string{KeyID: "900007", KeyParent: "a", KeyBorn: "2026-12-05T10:00:00Z"}}
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), fork)}
	mountResults(m.Machine, "a-2", 900007, "a")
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

func TestCreatedMountsTheDatasetRwThenTheBindRo(t *testing.T) {
	m, part := mountsHost(t)
	if err := part.Created(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if got, want := runs(m.Calls), []string{mountA2, bindA2}; !slices.Equal(got, want) {
		t.Errorf("runs = %q, want %q", got, want)
	}
	for dir, mode := range map[string]uint32{forksDir: 0o700, "/var/lib/ws/forks/a-2": 0o755, "/var/lib/ws/forks/a-2/rootfs": 0o755} {
		if got, ok := m.Dirs[dir]; !ok || uint32(got) != mode {
			t.Errorf("directory %s = %o (%v), want %o", dir, got, ok, mode)
		}
	}
}

// A mount that mountinfo shows read-only is the service's, kept over a restart: no command runs.
func TestMountIsReadFromMountinfo(t *testing.T) {
	m, part := mountsHost(t)
	m.Files[mountinfo] = []byte(mountLineOf("a-5", "rw") + mountLineOf("a-2", "ro,relatime"))
	if err := part.Created(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if got := runs(m.Calls); len(got) != 0 {
		t.Errorf("runs = %q, want none", got)
	}
}

// A mount that stayed read-write, as where the service stopped between the two, takes the bind alone.
func TestARwMountTakesTheBindAlone(t *testing.T) {
	m, part := mountsHost(t)
	m.Files[mountinfo] = []byte(mountLineOf("a-2", "rw,relatime"))
	if err := part.Created(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if got, want := runs(m.Calls), []string{bindA2}; !slices.Equal(got, want) {
		t.Errorf("runs = %q, want %q", got, want)
	}
}

// A bind that fails leaves no read-write mount behind.
func TestAFailedBindUnmounts(t *testing.T) {
	m, part := mountsHost(t)
	m.Results["mount -o remount,bind,ro,nosuid,nodev /var/lib/ws/forks/a-2"] = effecttest.Result{Err: errors.New("exit status 32")}
	if err := part.Created(t.Context(), forkOf); err == nil {
		t.Fatal("Created passed, want the bind's failure")
	}
	if got, want := runs(m.Calls), []string{mountA2, bindA2, umountA2}; !slices.Equal(got, want) {
		t.Errorf("runs = %q, want %q", got, want)
	}
}

func TestRemovingUnmountsThenRemovesTheDirectory(t *testing.T) {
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
	m, part := mountsHost(t)
	if err := part.Removing(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if got := runs(m.Calls); len(got) != 0 {
		t.Errorf("runs = %q, want none", got)
	}
}

// After a boot mountinfo holds no mount of the service's: reconcile mounts each born fork again.
func TestReconcileRemountsAfterABoot(t *testing.T) {
	m, part := mountsHost(t)
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got, want := runs(m.Calls), []string{mountA2, bindA2}; !slices.Equal(got, want) {
		t.Errorf("runs = %q, want %q", got, want)
	}
}

func TestReconcileKeepsAHeldMount(t *testing.T) {
	m, part := mountsHost(t)
	m.Files[mountinfo] = []byte(mountLineOf("a-2", "ro"))
	m.Dirs[forksDir], m.Dirs["/var/lib/ws/forks/a-2"] = 0o700, 0o755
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
// meets no busy dataset. Once the removal ends, a fork that Incus kept mounts again.
func TestReconcileMountsNoForkWhoseRemovalIsInFlight(t *testing.T) {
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
	if got, want := runs(m.Calls), []string{mountA2, bindA2}; !slices.Equal(got, want) {
		t.Errorf("runs = %q, want %q once the removal ended", got, want)
	}
}
