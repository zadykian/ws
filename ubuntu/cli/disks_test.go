package cli

import (
	"strings"
	"testing"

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
	m := effecttest.NewMachine()
	status, _, stderr := runDisks(m, 1000, "smart")
	if status != 1 || !strings.Contains(stderr, "run it as root") || len(m.Calls) != 0 {
		t.Errorf("status %d, stderr %q, calls %q", status, stderr, m.Calls)
	}
}
