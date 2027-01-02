package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The host runs SigNoz's steps as the guest does, over the host's values.
func TestHostSignozPasswordWritesOnce(t *testing.T) {
	t.Parallel()
	p := rootProcess()
	m := p.Machine.(*effecttest.Machine)
	m.Dirs["/opt/signoz"] = 0o755
	if status, _, stderr := runWs(p, "", "ubuntu", "host", "signoz", "password"); status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
	if first := string(m.Files["/opt/signoz/root.env"]); first == "" || m.Modes["/opt/signoz/root.env"] != 0o600 {
		t.Errorf("root.env = %q, mode %o; want a password, 600", first, m.Modes["/opt/signoz/root.env"])
	}
}

func TestHostSignozVolumeRefusesAGuestsKey(t *testing.T) {
	t.Parallel()
	p := rootProcess()
	p.Machine.(*effecttest.Machine).Files[hostVars] = []byte("WS_NVIDIA_GPU_ENABLED: true\n")
	status, _, stderr := runWs(p, "", "ubuntu", "host", "signoz", "volume", "--check")
	if status != 1 || !strings.Contains(stderr, "WS_NVIDIA_GPU_ENABLED") {
		t.Errorf("status = %d, stderr = %q; want the key refused", status, stderr)
	}
}
