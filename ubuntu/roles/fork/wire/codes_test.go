package wire

import "testing"

// The exits are the sysexits.h values that scripts and the help rely on, and the not-found code is
// the string that the client matches.
func TestExitCodesKeepTheirValues(t *testing.T) {
	t.Parallel()
	got := map[string]int{"guarded": ExitGuarded, "running": ExitRunning, "usage": ExitUsage, "no input": ExitNoInput,
		"software": ExitSoftware, "temp fail": ExitTempFail, "no perm": ExitNoPerm}
	want := map[string]int{"guarded": 3, "running": 4, "usage": 64, "no input": 66, "software": 70, "temp fail": 75, "no perm": 77}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("exit %s = %d, want %d", k, got[k], v)
		}
	}
	if CodeNotFound != "not-found" {
		t.Errorf("CodeNotFound = %q", CodeNotFound)
	}
}
