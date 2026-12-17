package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The VPN's profile is the fleet's, not the server's, so a removal leaves it, and reads no profile.
func TestRemoveLeavesTheVPNProfile(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	m.Results["profiles list"] = effecttest.Result{Out: []byte(vpnShown)}
	m.Results[bootstrapLine] = effecttest.Result{}
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 0 || !strings.Contains(stdout, "removed lab") {
		t.Fatalf("status = %d, stdout = %q, stderr = %q; want lab removed", status, stdout, stderr)
	}
	if callAt(m.Calls, "profiles ") >= 0 || callAt(m.Calls, "scutil ") >= 0 {
		t.Errorf("calls %q; want the VPN's profile left alone", m.Calls)
	}
}
