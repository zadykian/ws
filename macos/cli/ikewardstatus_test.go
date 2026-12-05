package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/values"
)

func TestIkewardStatusExitsWithIkewardsStatusAndPrintsTheReport(t *testing.T) {
	for _, c := range []struct {
		name string
		vpn  error
		want int
	}{
		{"on", nil, 0},
		{"failing", exitError(3), 1},
	} {
		p, m := switchFixture()
		m.Results[ikewardStatus] = effecttest.Result{Err: c.vpn}
		status, stdout, stderr := runWs(p, "macos", "ikeward", "status")
		if status != c.want || !strings.Contains(stdout, "ikeward: ") || stderr != "" {
			t.Errorf("%s: status = %d, stdout = %q, stderr = %q, want %d and the report", c.name, status, stdout, stderr, c.want)
		}
		if slices.Contains(m.Calls, "root "+ikewardOn) || slices.Contains(m.Calls, "root "+ikewardOff) {
			t.Errorf("%s: calls = %q, want a reading alone", c.name, m.Calls)
		}
	}
}

func TestIkewardStatusExitsFiveWhereOff(t *testing.T) {
	p, m := switchFixture()
	m.Results[ikewardStatus] = effecttest.Result{Err: exitError(5)}
	status, stdout, stderr := runWs(p, "macos", "ikeward", "status")
	if status != 5 || !strings.Contains(stdout, "ikeward: off") || stderr != "" {
		t.Errorf("status = %d, stdout = %q, stderr = %q, want 5 and no word on stderr", status, stdout, stderr)
	}
}

// status reads ikeward's own and nothing of ws's: no values, so a server that holds no keys is no
// matter.
func TestIkewardStatusReadsNoValues(t *testing.T) {
	p, m := switchFixture()
	m.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text("WS_SLOT", "1"))
	m.Results[ikewardStatus] = effecttest.Result{}
	status, stdout, _ := runWs(p, "macos", "ikeward", "status")
	if status != 0 || stdout != "ikeward: on\n" {
		t.Errorf("status = %d, stdout = %q, want 0 and ikeward's line alone", status, stdout)
	}
}
