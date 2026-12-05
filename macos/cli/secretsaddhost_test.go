package cli

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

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
