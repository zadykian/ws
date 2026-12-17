package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The unit's check fails where a link saves power and sets nothing, and its run sets it off.
func TestWifiCheckFailsWhereALinkSavesPower(t *testing.T) {
	t.Parallel()
	p := rootProcess()
	m := p.Machine.(*effecttest.Machine)
	m.Dirs["/sys/class/net"] = 0o755
	m.Dirs["/sys/class/net/wlp4s0/wireless"] = 0o755
	m.Dirs["/sys/class/net/wlp4s0"] = 0o755
	m.Results["iw dev wlp4s0 get power_save"] = effecttest.Result{Out: []byte("Power save: on\n")}
	m.Results["iw dev wlp4s0 set power_save off"] = effecttest.Result{}
	status, _, stderr := runWs(p, "", "ubuntu", "host", "wifi", "--check")
	if want := "ws ubuntu host wifi: to do: turn power save off on wlp4s0\n"; status != 1 || !strings.HasSuffix(stderr, want) {
		t.Errorf("status = %d, stderr = %q; want 1 and %q", status, stderr, want)
	}
	if slices.Contains(m.Calls, "root iw dev wlp4s0 set power_save off") {
		t.Error("--check set the power save")
	}
	if status, _, stderr = runWs(p, "", "ubuntu", "host", "wifi"); status != 0 || !slices.Contains(m.Calls, "root iw dev wlp4s0 set power_save off") {
		t.Errorf("run: status = %d, stderr = %q, calls %q", status, stderr, m.Calls)
	}
}
