package cli

import (
	"errors"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

func TestTunnelLoadedFollowsLaunchd(t *testing.T) {
	p := fakeProcess()
	m := p.Machine.(*effecttest.Machine)
	m.Results["launchctl print system/com.github.zadykian.ws-tunnel.ws"] = effecttest.Result{Err: errors.New("not loaded")}
	if status, _, stderr := runWs(p, "macos", "tunnel", "loaded", "--server", "ws"); status != 1 ||
		stderr != "ws macos tunnel loaded: launchd has not loaded the daemon com.github.zadykian.ws-tunnel.ws\n" {
		t.Errorf("not loaded: status = %d, stderr = %q; want 1", status, stderr)
	}
	m.Results["launchctl print system/com.github.zadykian.ws-tunnel.ws"] = effecttest.Result{}
	if status, _, stderr := runWs(p, "macos", "tunnel", "loaded", "--server", "ws"); status != 0 || stderr != "" {
		t.Errorf("loaded: status = %d, stderr = %q; want 0", status, stderr)
	}
}
