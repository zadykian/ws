package incus

import (
	"context"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	poolList = "incus storage list --format json"
	// zfsPool is what incus lists for a ZFS pool made on a partition: source holds the pool's
	// name after the create, and volatile.initial_source the partition (docs: storage_zfs).
	zfsPool = `[{"name":"default","driver":"dir","config":{"source":"/var/lib/incus/storage-pools/default"}},
{"name":"ws","description":"ws's pool","driver":"zfs","status":"Created","used_by":["/1.0/profiles/default"],
"config":{"source":"ws","volatile.initial_source":"/dev/disk/by-partuuid/0a1b","volume.zfs.remove_snapshots":"true","volume.zfs.reserve_space":"true","volume.zfs.use_refquota":"true","zfs.pool_name":"ws"},"locations":["none"]}]`
)

func poolOn(m *effecttest.Machine, source string) []string {
	r, err := Pool(m, source).Plan(context.Background())
	if err != nil {
		return []string{"error: " + err.Error()}
	}
	var heads []string
	for _, c := range r {
		head, _, _ := strings.Cut(c.String(), "\n")
		heads = append(heads, head)
	}
	return heads
}

func TestAMissingPoolIsCreatedOnTheHostsPartition(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[poolList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus storage create ws zfs"] = effecttest.Result{}
	m.Files["/dev/disk/by-partuuid/0a1b"] = nil
	changes, err := Pool(m, "/dev/disk/by-partuuid/0a1b").Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	want := "config:\n    source: /dev/disk/by-partuuid/0a1b\n    volume.zfs.remove_snapshots: \"true\"\n    volume.zfs.reserve_space: \"true\"\n    volume.zfs.use_refquota: \"true\"\ndescription: ws's pool\n"
	if m.Inputs[0] != want {
		t.Errorf("stdin = %q, want %q", m.Inputs[0], want)
	}
}

// A cloud VM's attached volume is a whole disk, which its stable name gives.
func TestAMissingPoolIsCreatedOnAWholeDisk(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[poolList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus storage create ws zfs"] = effecttest.Result{}
	m.Files["/dev/disk/by-id/scsi-0HC_Volume_101"] = nil
	changes, err := Pool(m, "/dev/disk/by-id/scsi-0HC_Volume_101").Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.Inputs[0], "source: /dev/disk/by-id/scsi-0HC_Volume_101\n") {
		t.Errorf("stdin = %q, want the disk as the source", m.Inputs[0])
	}
}

// With no value, the pool takes ws-pool in root's group, by its LVM path.
func TestAMissingPoolIsCreatedOnRootsPoolVolume(t *testing.T) {
	t.Parallel()
	m := rootOn("ext4", 232, 0)
	m.Results[poolList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus storage create ws zfs"] = effecttest.Result{}
	m.Links["/dev/ubuntu-vg/ws-pool"] = "/dev/dm-1"
	m.Files["/dev/dm-1"] = nil
	source, err := PoolSource(t.Context(), m, values.Incus{})
	if err != nil || source != "/dev/ubuntu-vg/ws-pool" {
		t.Fatalf("PoolSource = %q, %v; want ws-pool's path", source, err)
	}
	changes, err := Pool(m, source).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil || !strings.Contains(m.Inputs[0], "source: /dev/ubuntu-vg/ws-pool\n") {
		t.Errorf("apply = %v, stdin = %q; want ws-pool as the source", err, m.Inputs)
	}
}

// The plan of a fresh host gives ws-pool's path before lvm makes it. The create refuses a device
// that is still missing, or a link that leads nowhere.
func TestAMissingPoolDeviceIsRefusedAtCreate(t *testing.T) {
	t.Parallel()
	m := rootOn("ext4", 100, 828)
	m.Results[poolList] = effecttest.Result{Out: []byte("[]")}
	source, err := PoolSource(t.Context(), m, values.Incus{})
	if err != nil {
		t.Fatal(err)
	}
	for _, link := range []bool{false, true} {
		if link {
			m.Links[source] = "/dev/dm-1"
		}
		_, err := Pool(m, source).Plan(t.Context())
		if err == nil || !strings.Contains(err.Error(), "the pool's device /dev/ubuntu-vg/ws-pool is missing") ||
			!strings.Contains(err.Error(), "ws ubuntu host incus lvm") {
			t.Errorf("a link %v: err = %v, want the device missing and the step named", link, err)
		}
	}
}

func TestThePoolSourceIsTheValueWhereSet(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	source, err := PoolSource(t.Context(), m, values.Incus{PoolSource: "/dev/loop9"})
	if err != nil || source != "/dev/loop9" || len(m.Calls) != 0 {
		t.Errorf("PoolSource = %q, %v, calls %q; want the value, with nothing read", source, err, m.Calls)
	}
}

func TestThePoolSourceOfARootOnNoLVMIsRefused(t *testing.T) {
	t.Parallel()
	m := rootOn("ext4", 100, 828)
	m.Results[lsblkRun] = effecttest.Result{Out: []byte(`{"blockdevices":[` +
		`{"name":"sda","path":"/dev/sda","type":"disk","size":1000000000000,"maj:min":"8:0","children":[` +
		`{"name":"sda2","path":"/dev/sda2","type":"part","size":990000000000,"maj:min":"252:0"}]}]}`)}
	if _, err := PoolSource(t.Context(), m, values.Incus{}); err == nil || !strings.Contains(err.Error(), "on no LVM volume") {
		t.Errorf("err = %v, want root on no LVM refused", err)
	}
}

// ZFS's create sets source to the pool's name, so the plan compares the partition with
// volatile.initial_source, which a pool in sync holds.
func TestAPoolOnItsPartitionIsLeftAlone(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[poolList] = effecttest.Result{Out: []byte(zfsPool)}
	if got := poolOn(m, "/dev/disk/by-partuuid/0a1b"); len(got) != 0 {
		t.Errorf("changes = %v, want none", got)
	}
}

// A pool made on a partition, once the value is unset, sits on no ws-pool: Incus moves none.
func TestAPoolOnAnotherDeviceThanPoolVolumeIsRefused(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[poolList] = effecttest.Result{Out: []byte(zfsPool)}
	got := poolOn(m, "/dev/ubuntu-vg/ws-pool")
	if len(got) != 1 || !strings.Contains(got[0], "/dev/disk/by-partuuid/0a1b") || !strings.Contains(got[0], "/dev/ubuntu-vg/ws-pool") {
		t.Errorf("result = %v, want a refusal that names both devices", got)
	}
}

func TestAPoolOnAnotherPartitionIsRefused(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[poolList] = effecttest.Result{Out: []byte(zfsPool)}
	got := poolOn(m, "/dev/disk/by-partuuid/ffff")
	if len(got) != 1 || !strings.Contains(got[0], "/dev/disk/by-partuuid/0a1b") || !strings.Contains(got[0], "/dev/disk/by-partuuid/ffff") {
		t.Errorf("result = %v, want a refusal that names both partitions", got)
	}
}

func TestAPoolWithNoInitialSourceHoldsItsPartitionInSource(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[poolList] = effecttest.Result{Out: []byte(`[{"name":"ws","description":"ws's pool","config":{"source":"/dev/vdb1","volume.zfs.remove_snapshots":"true","volume.zfs.reserve_space":"true","volume.zfs.use_refquota":"true"}}]`)}
	if got := poolOn(m, "/dev/vdb1"); len(got) != 0 {
		t.Errorf("changes = %v, want none: without volatile.initial_source, source is the partition", got)
	}
}

func TestADifferingDescriptionIsEdited(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[poolList] = effecttest.Result{Out: []byte(strings.Replace(zfsPool, "ws's pool", "mine", 1))}
	got := poolOn(m, "/dev/disk/by-partuuid/0a1b")
	if len(got) != 1 || got[0] != "edit the storage pool ws: description" {
		t.Errorf("changes = %v", got)
	}
}

// A quota that counts the snapshots fills with them, and ZFS restores the latest snapshot alone.
func TestAPoolWithoutRefquotaOrSnapshotRemovalIsEdited(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	old := strings.NewReplacer(`"volume.zfs.remove_snapshots":"true",`, "", `"volume.zfs.use_refquota":"true",`, "").Replace(zfsPool)
	m.Results[poolList] = effecttest.Result{Out: []byte(old)}
	got := poolOn(m, "/dev/disk/by-partuuid/0a1b")
	if len(got) != 1 || got[0] != "edit the storage pool ws: config.volume.zfs.remove_snapshots, config.volume.zfs.use_refquota" {
		t.Errorf("changes = %v", got)
	}
}

// A quota that no reservation holds leaves a guest's space to the others' snapshots.
func TestAPoolThatReservesNoQuotaIsEdited(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[poolList] = effecttest.Result{Out: []byte(strings.Replace(zfsPool, `"volume.zfs.reserve_space":"true",`, "", 1))}
	got := poolOn(m, "/dev/disk/by-partuuid/0a1b")
	if len(got) != 1 || got[0] != "edit the storage pool ws: config.volume.zfs.reserve_space" {
		t.Errorf("changes = %v", got)
	}
}

func TestPoolBytesReadsTheZpool(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["zpool list -H -p -o size ws"] = effecttest.Result{Out: []byte("103079215104\n")}
	if n, err := PoolBytes(t.Context(), m); err != nil || n != 96<<30 {
		t.Errorf("PoolBytes = %d, %v, want 96 GiB", n, err)
	}
	m.Results["zpool list -H -p -o size ws"] = effecttest.Result{Out: []byte("96G\n")}
	if _, err := PoolBytes(t.Context(), m); err == nil || !strings.Contains(err.Error(), `"96G"`) {
		t.Errorf("PoolBytes of 96G = %v, want it refused", err)
	}
	delete(m.Results, "zpool list -H -p -o size ws")
	if _, err := PoolBytes(t.Context(), m); err == nil || !strings.Contains(err.Error(), "the pool ws") {
		t.Errorf("PoolBytes with no pool = %v, want the pool named", err)
	}
}

// The pool's free share counts its root's available bytes over its size less the reservations, a
// dataset's larger one alone.
func TestPoolFreeCountsTheReservations(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["zpool list -H -p -o size ws"] = effecttest.Result{Out: []byte("1000\n")}
	m.Results["zfs get -Hp -o value available ws"] = effecttest.Result{Out: []byte("300\n")}
	m.Results["zfs list -Hp -r -t filesystem,volume -o reservation,refreservation ws"] = effecttest.Result{
		Out: []byte("0\t0\n0\tnone\n250\t250\n0\t100\n150\t120\n"),
	}
	if avail, unreserved, err := PoolFree(t.Context(), m); err != nil || avail != 300 || unreserved != 500 {
		t.Errorf("PoolFree = %d, %d, %v; want 300 of 500", avail, unreserved, err)
	}
	m.Results["zfs list -Hp -r -t filesystem,volume -o reservation,refreservation ws"] = effecttest.Result{Out: []byte("1000\t0\n100\t0\n")}
	if _, unreserved, err := PoolFree(t.Context(), m); err != nil || unreserved != -100 {
		t.Errorf("PoolFree's unreserved = %d, %v; want -100, the pool reserved whole", unreserved, err)
	}
	m.Results["zfs list -Hp -r -t filesystem,volume -o reservation,refreservation ws"] = effecttest.Result{Out: []byte("10G\t0\n")}
	if _, _, err := PoolFree(t.Context(), m); err == nil || !strings.Contains(err.Error(), `"10G\t0"`) {
		t.Errorf("PoolFree of a size with a unit = %v, want it refused", err)
	}
	m.Results["zfs get -Hp -o value available ws"] = effecttest.Result{Err: effecttest.ExitError(1)}
	if _, _, err := PoolFree(t.Context(), m); err == nil || !strings.Contains(err.Error(), "the pool ws") {
		t.Errorf("PoolFree with no available = %v, want the pool named", err)
	}
}
