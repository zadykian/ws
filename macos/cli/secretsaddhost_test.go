package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/macos/values"
)

// A host that no guest names yet, as a cloud host's first add finds it, and a host of guests take
// the same path.
func TestSecretsAddTakesAHostWithOrWithoutGuests(t *testing.T) {
	p, mac := addFixture(nil)
	mac.Machine.Files["/etc/ws/servers/ws/values.yml"] = []byte(values.Text("WS_HOST", "lab", "WS_SLOT", "0"))
	if status, _, stderr := addWs(p, "", "lab"); status != 0 || callAt(mac.Calls, runLine) < 0 {
		t.Errorf("add of a host of a guest: status = %d, stderr = %q, calls %q", status, stderr, mac.Calls)
	}
}

func TestSecretsAddRefusesAGuestNamingItsHost(t *testing.T) {
	p, mac := addFixture(nil)
	mac.Machine.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text("WS_HOST", "ws", "WS_SLOT", "1"))
	status, _, stderr := addWs(p, "", "lab")
	if want := "lab is a guest of ws, whose keeper holds its secrets: run ws macos secrets add ws"; status != 1 ||
		!strings.Contains(stderr, want) {
		t.Errorf("add of a guest: status = %d, stderr = %q; want 1 and %q", status, stderr, want)
	}
	if i := callAt(mac.Calls, "run "); i >= 0 {
		t.Errorf("add of a guest ran %q, want nothing run", mac.Calls[i])
	}
}

// A server that names itself as its host is no host of itself: add refuses its file.
func TestSecretsAddRefusesAServerThatNamesItselfAsItsHostForItsFile(t *testing.T) {
	p, mac := addFixture(nil)
	mac.Machine.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text("WS_HOST", "lab", "WS_SLOT", "1"))
	status, _, stderr := addWs(p, "", "lab")
	if want := "WS_HOST=lab names the guest's own server"; status != 1 || !strings.Contains(stderr, want) ||
		strings.Contains(stderr, "is the host of") {
		t.Errorf("status = %d, stderr = %q; want 1 and %q", status, stderr, want)
	}
	if i := callAt(mac.Calls, "run "); i >= 0 {
		t.Errorf("add ran %q, want nothing run", mac.Calls[i])
	}
}
