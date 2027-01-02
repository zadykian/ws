package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
)

// A host that names the pool's device keeps root's group unchanged, by the unit and by the command.
func TestIncusLVMIsOffWhereThePoolSourceIsSet(t *testing.T) {
	t.Parallel()
	m, out := effecttest.NewMachine(), &effecttest.Out{}
	units := loadHost(t, kind.Env{M: m, Out: out}, hostPlaced(t, "WS_INCUS_POOL_SOURCE: /dev/loop9\n"))
	if got := applyUnit(t, units, "state/incus-lvm"); got != nil {
		t.Errorf("plan %q, want none", got)
	}
	if !slices.ContainsFunc(out.Lines, func(l string) bool { return strings.Contains(l, "state/incus-lvm: off on this machine") }) {
		t.Errorf("out %q, want the unit said off", out.Lines)
	}
	m.Files["/etc/ws/values.yml"] = []byte("---\nWS_INCUS_POOL_SOURCE: /dev/loop9\n")
	if err := runIncus(m, "lvm"); err != nil || slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, "lsblk") }) {
		t.Errorf("lvm = %v, calls %q; want nothing read", err, m.Calls)
	}
}

func TestIncusZFSFileSetsTheAshiftFloor(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Dirs["/etc"] = 0o755
	m.Dirs["/etc/modprobe.d"] = 0o755
	if got := applyUnit(t, loadHost(t, kind.Env{M: m}, hostPlaced(t, "")), "file/incus-zfs"); len(got) != 1 {
		t.Fatalf("plan %q, want the one write", got)
	}
	if text := string(m.Files["/etc/modprobe.d/ws-zfs.conf"]); !strings.HasSuffix(text, "\noptions zfs zfs_vdev_min_auto_ashift=12\n") {
		t.Errorf("ws-zfs.conf:\n%s", text)
	}
}

// With no value, the pool takes ws-pool beside root: a root on a partition has none, and the key
// is named.
func TestIncusPoolOfARootOnNoLVMFailsNamingTheKey(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["incus storage list --format json"] = effecttest.Result{Out: []byte("[]")}
	m.Files["/proc/self/mountinfo"] = []byte("29 1 8:1 / / rw - ext4 /dev/sda1 rw\n")
	m.Results["lsblk --json --bytes --output NAME,PATH,TYPE,SIZE,MAJ:MIN"] = effecttest.Result{Out: []byte(
		`{"blockdevices":[{"name":"sda","path":"/dev/sda","type":"disk","size":256000000000,"maj:min":"8:0","children":[` +
			`{"name":"sda1","path":"/dev/sda1","type":"part","size":255000000000,"maj:min":"8:1"}]}]}`)}
	if err := runIncus(m, "pool"); err == nil || !strings.Contains(err.Error(), "WS_INCUS_POOL_SOURCE") {
		t.Errorf("pool = %v, want the key named", err)
	}
}
