package cli

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const smartShow = "systemctl show -p ConditionResult -p ConditionTimestampMonotonic smartmontools.service"

func runDisks(m *effecttest.Machine, euid int, args ...string) (int, string, string) {
	p := fakeProcess()
	p.Machine, p.Euid = m, euid
	return runWs(p, "", append([]string{"ubuntu", "host", "disks"}, args...)...)
}

// smart prints each failing drive and exits 1; a skipped smartd passes with its note.
func TestDisksSmartPrintsEachFailingDrive(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[smartShow] = effecttest.Result{Out: []byte("ConditionResult=yes\nConditionTimestampMonotonic=7\n")}
	m.Results["smartctl --scan -j"] = effecttest.Result{Out: []byte(`{"devices":[{"name":"/dev/sda","type":"sat"},{"name":"/dev/sdb","type":"sat"}]}`)}
	m.Results["smartctl -H -j -n standby -d sat /dev/sda"] = effecttest.Result{Out: []byte(`{"smart_status":{"passed":false}}`), Err: effecttest.ExitError(8)}
	m.Results["smartctl -H -j -n standby -d sat /dev/sdb"] = effecttest.Result{Out: []byte(`{}`)}
	status, stdout, stderr := runDisks(m, 0, "smart")
	if want := "/dev/sdb: no SMART status\n/dev/sda: SMART reports the drive failing\n"; status != 1 || stdout != want || stderr != "" {
		t.Errorf("status %d, stdout %q, stderr %q; want 1 and %q", status, stdout, stderr, want)
	}
	m.Results[smartShow] = effecttest.Result{Out: []byte("ConditionResult=no\nConditionTimestampMonotonic=7\n")}
	status, stdout, _ = runDisks(m, 0, "smart")
	if want := "smartd's unit is skipped, as on a virtual machine\nsmart: no drive reports failing\n"; status != 0 || stdout != want {
		t.Errorf("status %d, stdout %q; want 0 and %q", status, stdout, want)
	}
}

func TestDisksRefusesAnyoneButRoot(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	status, _, stderr := runDisks(m, 1000, "smart")
	if status != 1 || !strings.Contains(stderr, "run it as root") || len(m.Calls) != 0 {
		t.Errorf("status %d, stderr %q, calls %q", status, stderr, m.Calls)
	}
}

// spaceHost is a host whose root keeps rootAvail of 100 blocks, and whose pool of 1000 bytes
// reserves 600 and has poolAvail.
func spaceHost(rootAvail, poolAvail string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results["stat -f -c %S %b %a /"] = effecttest.Result{Out: []byte("4096 100 " + rootAvail + "\n")}
	m.Results["zpool list -H -p -o size ws"] = effecttest.Result{Out: []byte("1000\n")}
	m.Results["zfs get -Hp -o value available ws"] = effecttest.Result{Out: []byte(poolAvail + "\n")}
	m.Results["zfs list -Hp -r -t filesystem,volume -o reservation,refreservation ws"] = effecttest.Result{Out: []byte("0\t0\n0\t600\n")}
	return m
}

// space prints each share beside its floor, and exits 1 where one falls under it. The floors come
// from the values.
func TestDisksSpaceHoldsEachFloor(t *testing.T) {
	t.Parallel()
	m := spaceHost("40", "200")
	status, stdout, _ := runDisks(m, 0, "space")
	want := "/ keeps 40% free, at least WS_DISKS_ROOT_FREE_PERCENT's 15%\n" +
		"the pool ws's unreserved space keeps 50% free, at least WS_DISKS_POOL_FREE_PERCENT's 15%\nspace: each keeps its floor\n"
	if status != 0 || stdout != want {
		t.Errorf("status %d, stdout %q; want 0 and %q", status, stdout, want)
	}
	m = spaceHost("9", "40")
	status, stdout, _ = runDisks(m, 0, "space")
	want = "/ keeps 9% free, under WS_DISKS_ROOT_FREE_PERCENT's 15%\n" +
		"the pool ws's unreserved space keeps 10% free, under WS_DISKS_POOL_FREE_PERCENT's 15%\n"
	if status != 1 || stdout != want {
		t.Errorf("status %d, stdout %q; want 1 and %q", status, stdout, want)
	}
	m.Files[hostVars] = []byte("WS_DISKS_ROOT_FREE_PERCENT: 5\nWS_DISKS_POOL_FREE_PERCENT: 10\n")
	if status, stdout, _ = runDisks(m, 0, "space"); status != 0 {
		t.Errorf("status %d, stdout %q; want the values' lower floors to pass", status, stdout)
	}
	m.Results["zfs list -Hp -r -t filesystem,volume -o reservation,refreservation ws"] = effecttest.Result{Out: []byte("0\t1000\n")}
	if status, stdout, _ = runDisks(m, 0, "space"); status != 1 || !strings.Contains(stdout, "the reservations take the pool ws whole\n") {
		t.Errorf("status %d, stdout %q; want the pool reserved whole", status, stdout)
	}
}

// A read that fails is a fault of its own part, and drops no fault of the other.
func TestDisksSpaceKeepsAFaultBesideAFailedRead(t *testing.T) {
	t.Parallel()
	m := spaceHost("9", "200")
	m.Results["zpool list -H -p -o size ws"] = effecttest.Result{Err: effecttest.ExitError(1)}
	status, stdout, _ := runDisks(m, 0, "space")
	if got := string(m.Files["/run/ws/doctor/disks-space"]); status != 1 || got != "/\nthe pool ws\n" || !strings.HasPrefix(stdout, "/ keeps 9% free, under ") {
		t.Errorf("status %d, stdout %q, subjects %q; want both parts", status, stdout, got)
	}
	m = spaceHost("40", "40")
	m.Results["stat -f -c %S %b %a /"] = effecttest.Result{Err: effecttest.ExitError(1)}
	status, stdout, _ = runDisks(m, 0, "space")
	if got := string(m.Files["/run/ws/doctor/disks-space"]); status != 1 || got != "/\nthe pool ws\n" || !strings.Contains(stdout, "unreserved space keeps 10% free") {
		t.Errorf("status %d, stdout %q, subjects %q; want both parts", status, stdout, got)
	}
}

// snapshots names each guest of the list with no fresh snapshot, and one that Incus lacks. It reads
// each guest alone, so no fork.
func TestDisksSnapshotsNamesAStaleGuest(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte(guestsFile)
	stamp := func(h int) string { return time.Now().Add(-time.Duration(h) * time.Hour).UTC().Format(time.RFC3339) }
	list := func(lab int) []byte {
		return []byte(`[{"name":"lab","created_at":"` + stamp(500) + `","snapshots":[{"name":"snap9","created_at":"` + stamp(lab) + `"}]}]`)
	}
	m.Results["incus list name=lab --format json"] = effecttest.Result{Out: list(72)}
	status, stdout, _ := runDisks(m, 0, "snapshots")
	if status != 1 || stdout != "lab: its newest snapshot is 72 hours old\n" {
		t.Errorf("status %d, stdout %q; want lab's old snapshot alone", status, stdout)
	}
	m.Results["incus list name=lab --format json"] = effecttest.Result{Out: list(20)}
	if status, stdout, _ = runDisks(m, 0, "snapshots"); status != 0 || stdout != "snapshots: the list's 1 guests each hold a fresh one\n" {
		t.Errorf("status %d, stdout %q; want a pass", status, stdout)
	}
	m.Results["incus list name=lab --format json"] = effecttest.Result{Out: []byte("[]")}
	if status, stdout, _ = runDisks(m, 0, "snapshots"); status != 1 || stdout != "lab: no instance\n" {
		t.Errorf("status %d, stdout %q; want the missing lab named", status, stdout)
	}
}

// A guest whose read fails is a fault of its own, and drops no fault of another guest.
func TestDisksSnapshotsKeepsAFaultBesideAFailedRead(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte(guestsFile + "  - {name: main, address: 10.99.72.11, cpu: 4, memory: 8GiB, disk: 200GiB, docker: 100GiB}\n")
	m.Results["incus list name=lab --format json"] = effecttest.Result{Err: errors.New("incusd is down")}
	m.Results["incus list name=main --format json"] = effecttest.Result{Out: []byte("[]")}
	status, stdout, _ := runDisks(m, 0, "snapshots")
	if got := string(m.Files["/run/ws/doctor/disks-snapshots"]); status != 1 || got != "lab\nmain\n" || stdout != "lab: incusd is down\nmain: no instance\n" {
		t.Errorf("status %d, stdout %q, subjects %q; want both guests", status, stdout, got)
	}
}
