package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

func TestIkewardStatusPassesAHostWithTheVPNOff(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	status, stdout, _ := runIkeward(m, nil, "status")
	if status != 0 || stdout != "ikeward: the VPN is off, so the host runs none\n" {
		t.Errorf("status = %d, stdout %q", status, stdout)
	}
	for _, c := range m.Calls {
		if !strings.HasPrefix(c, "read ") {
			t.Errorf("calls %q; want reads of the values alone", m.Calls)
		}
	}
}

func TestIkewardStatusRunsTheStatusOnce(t *testing.T) {
	t.Parallel()
	m := ikewardMachine()
	m.Results[ikewardBin+" status"] = effecttest.Result{Out: []byte("connected to the made-up peer\n")}
	if status, stdout, _ := runIkeward(m, nil, "status"); status != 0 || stdout != "ikeward: the VPN is up\n" {
		t.Errorf("status = %d, stdout %q; want a pass with none of the output", status, stdout)
	}
	m.Results[ikewardBin+" status"] = effecttest.Result{Err: effecttest.ExitError(1)}
	status, stdout, _ := runIkeward(m, nil, "status")
	if status != 1 || !strings.HasPrefix(stdout, "ikeward status failed: ") {
		t.Errorf("status = %d, stdout %q; want the failure", status, stdout)
	}
	if n := strings.Count(strings.Join(m.Calls, "\n"), "run "+ikewardBin+" status"); n != 2 {
		t.Errorf("ikeward status ran %d times over two checks; want once each", n)
	}
}
