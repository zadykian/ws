package cli

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/values"
)

// A host that no guest names yet, as a cloud host's first add finds it, and a host of guests take
// the same path.
func TestSecretsAddTakesAHostWithOrWithoutGuests(t *testing.T) {
	p, mac := addFixture(nil)
	mac.Machine.Files["/etc/ws/servers/ws/values.yml"] = []byte(values.Text("WS_HOST", "lab", "WS_SLOT", "0"))
	if status, _, stderr := addWs(p, "yes\n", "lab"); status != 0 || callAt(mac.Calls, runLine) < 0 {
		t.Errorf("add of a host of a guest: status = %d, stderr = %q, calls %q", status, stderr, mac.Calls)
	}
}

func TestSecretsAddRefusesAGuestNamingItsHost(t *testing.T) {
	p, mac := addFixture(nil)
	mac.Machine.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text("WS_HOST", "ws", "WS_SLOT", "1"))
	status, _, stderr := addWs(p, "yes\n", "lab")
	if want := "lab is a guest of ws, whose secrets key opens its secrets: run ws macos secrets add ws"; status != 1 ||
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

func TestSecretsAddRefusesAHostWithNoSecretsKey(t *testing.T) {
	missing := effecttest.Result{Err: exec.Command("sh", "-c", "exit 1").Run()}
	for line, want := range map[string]string{
		pubLine:    "lab holds no /var/lib/ws/secrets-key/secrets-key.pub: run ws ubuntu host setup there first",
		deployLine: "lab holds no /var/lib/ws/keys/host/deploy.pub: run ws ubuntu host setup there first",
	} {
		p, mac := addFixture(nil)
		mac.Results[line] = missing
		status, _, stderr := addWs(p, "yes\n", "lab")
		if status != 1 || !strings.Contains(stderr, want) || cloned(mac.Calls) {
			t.Errorf("no %s: status = %d, stderr = %q, cloned = %v; want 1 and %q", line, status, stderr,
				cloned(mac.Calls), want)
		}
	}
}

func TestSecretsAddStopsWhereTheSecretsKeyIsNotTheConsoles(t *testing.T) {
	for _, stdin := range []string{"no\n", ""} {
		p, mac := addFixture(nil)
		status, _, stderr := addWs(p, stdin, "lab")
		if status != 1 || !strings.Contains(stderr, "secrets key of lab") || !strings.Contains(stderr, "nothing changed") {
			t.Errorf("the answer %q: status = %d, stderr = %q", stdin, status, stderr)
		}
		if len(mac.Fnoxed()) > 0 || len(mac.Landed()) > 0 || callAt(mac.Calls, " -X ") >= 0 || callAt(mac.Calls, runLine) >= 0 {
			t.Errorf("the answer %q changed the secrets or ran the setup: %q", stdin, mac.Calls)
		}
	}
}
