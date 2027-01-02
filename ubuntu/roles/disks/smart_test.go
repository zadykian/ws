package disks

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/fault"
)

const (
	showUnit = "systemctl show -p ConditionResult -p ConditionTimestampMonotonic smartmontools.service"
	scan     = "smartctl --scan -j"
)

// smartHost is a host whose smartd's unit shows unit, with the drives that scan lists.
func smartHost(unit, drives string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results[showUnit] = effecttest.Result{Out: []byte(unit)}
	m.Results[scan] = effecttest.Result{Out: []byte(`{"devices":[` + drives + `]}`)}
	return m
}

const ran = "ConditionResult=yes\nConditionTimestampMonotonic=4242\n"

// On a virtual machine smartd's unit skips itself, and the read reads no drive.
func TestSmartPassesWhereSmartdSkips(t *testing.T) {
	t.Parallel()
	m := smartHost("ConditionResult=no\nConditionTimestampMonotonic=4242\n", "")
	faults, notes, err := Smart(t.Context(), m)
	if err != nil || faults != nil || !slices.Equal(notes, []string{"smartd's unit is skipped, as on a virtual machine"}) {
		t.Errorf("faults %q, notes %q, err %v; want the skip's note alone", faults, notes, err)
	}
	if slices.Contains(m.Calls, "run "+scan) {
		t.Errorf("calls %q: a skipped unit reads no drive", m.Calls)
	}
}

// A unit that never started holds no result, which reads as no: its drives are read.
func TestSmartReadsTheDrivesOfAUnitThatNeverStarted(t *testing.T) {
	t.Parallel()
	m := smartHost("ConditionResult=no\nConditionTimestampMonotonic=0\n", "")
	if _, notes, err := Smart(t.Context(), m); err != nil || !slices.Equal(notes, []string{"smartctl finds no drive"}) {
		t.Errorf("notes %q, err %v; want the scan read", notes, err)
	}
}

// A drive that fails is a fault, whatever smartctl's exit; one that passes says nothing.
func TestSmartNamesAFailingDrive(t *testing.T) {
	t.Parallel()
	m := smartHost(ran, `{"name":"/dev/sda","type":"sat"},{"name":"/dev/nvme0","type":"nvme"}`)
	m.Results["smartctl -H -j -n standby -d sat /dev/sda"] = effecttest.Result{Out: []byte(`{"smart_status":{"passed":true}}`)}
	m.Results["smartctl -H -j -n standby -d nvme /dev/nvme0"] = effecttest.Result{
		Out: []byte(`{"smart_status":{"passed":false,"nvme":{"value":4}}}`), Err: effecttest.ExitError(8),
	}
	faults, notes, err := Smart(t.Context(), m)
	if err != nil || notes != nil || !slices.Equal(faults, []fault.Fault{{Subject: "/dev/nvme0", Text: "/dev/nvme0: SMART reports the drive failing"}}) {
		t.Errorf("faults %q, notes %q, err %v; want nvme0's fault alone", faults, notes, err)
	}
}

// A drive with no status, as one in standby or behind a bridge that passes no SMART, is a note.
func TestSmartNotesADriveWithNoStatus(t *testing.T) {
	t.Parallel()
	m := smartHost(ran, `{"name":"/dev/sdb","type":"sat"}`)
	m.Results["smartctl -H -j -n standby -d sat /dev/sdb"] = effecttest.Result{
		Out: []byte(`{"smartctl":{"messages":[{"string":"Device is in STANDBY mode, exit(2)"}]}}`), Err: effecttest.ExitError(2),
	}
	faults, notes, err := Smart(t.Context(), m)
	if err != nil || faults != nil || !slices.Equal(notes, []string{"/dev/sdb: no SMART status (Device is in STANDBY mode, exit(2))"}) {
		t.Errorf("faults %q, notes %q, err %v; want sdb's note", faults, notes, err)
	}
}

// A drive whose output is no JSON is a fault of its own, beside that of a drive that fails. A scan
// that gives none is the error, with smartctl's own where it failed.
func TestSmartFailsOnOutputThatIsNoJSON(t *testing.T) {
	t.Parallel()
	m := smartHost(ran, `{"name":"/dev/nvme0","type":"nvme"},{"name":"/dev/sda","type":"sat"}`)
	m.Results["smartctl -H -j -n standby -d nvme /dev/nvme0"] = effecttest.Result{Out: []byte(`{"smart_status":{"passed":false}}`)}
	m.Results["smartctl -H -j -n standby -d sat /dev/sda"] = effecttest.Result{Out: []byte("smartctl 7.5\n")}
	faults, _, err := Smart(t.Context(), m)
	if err != nil || len(faults) != 2 || faults[0].Subject != "/dev/nvme0" || faults[1].Subject != "/dev/sda" ||
		!strings.HasPrefix(faults[1].Text, "smartctl -H /dev/sda: its output is no JSON") {
		t.Errorf("faults %q, err %v; want nvme0's and the read of sda", faults, err)
	}
	m.Results[scan] = effecttest.Result{Err: effecttest.ExitError(1)}
	if _, _, err := Smart(t.Context(), m); err == nil || !strings.Contains(err.Error(), "smartctl --scan") {
		t.Errorf("err = %v, want the scan's failure", err)
	}
}
