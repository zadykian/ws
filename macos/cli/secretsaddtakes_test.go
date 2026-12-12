package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/internal/agekey"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

// olderDeploy is the deploy key of the host that ws-a named before.
const olderDeploy = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYOld"

// touchedSecrets says whether the calls ran fnox, landed, changed a deploy key or ran the setup.
func touchedSecrets(mac *secretstest.Mac) bool {
	return len(mac.Fnoxed()) > 0 || len(mac.Landed()) > 0 || callAt(mac.Calls, " -X ") >= 0 ||
		callAt(mac.Calls, runLine) >= 0
}

// ws-a holds another secrets key, as after a rebuild or where another host named ws-a answers. The
// question names the label, the older secrets key's fingerprint and what its host loses.
func TestSecretsAddNamesWhatItTakesFromAnotherHost(t *testing.T) {
	for _, c := range []struct {
		stdin string
		ok    bool
	}{{"yes\nyes\n", true}, {"yes\nno\n", false}, {"yes\n", false}} {
		p, mac := addFixture(heldBy(olderRecipient))
		status, _, stderr := addWs(p, c.stdin, "lab")
		for _, part := range []string{"label ws-a", agekey.Fingerprint(olderRecipient), "in fnox.ws-a.toml,"} {
			if !strings.Contains(stderr, part) {
				t.Errorf("the answers %q: stderr = %q, want %q in it", c.stdin, stderr, part)
			}
		}
		if (status == 0) != c.ok || touchedSecrets(mac) != c.ok {
			t.Errorf("the answers %q: status = %d, secrets touched = %v, stderr = %q", c.stdin, status,
				touchedSecrets(mac), stderr)
		}
		if !c.ok && !strings.Contains(stderr, "nothing changed") {
			t.Errorf("the answers %q: stderr = %q, want nothing changed", c.stdin, stderr)
		}
	}
}

// ws-a's deploy key holds another key: the question names it, and a no changes no deploy key.
func TestSecretsAddNamesTheDeployKeyItTakes(t *testing.T) {
	for stdin, ok := range map[string]bool{"yes\n": true, "no\n": false} {
		p, mac := addFixture(heldBy(labRecipient))
		mac.Keys = []secrets.DeployKey{{ID: 7, Title: "ws-a", Key: olderDeploy, ReadOnly: true}}
		status, _, stderr := addWs(p, stdin, "lab")
		for _, part := range []string{"The deploy key of lab, titled ws-a,", "the deploy key ws-a, of another key, goes"} {
			if !strings.Contains(stderr, part) {
				t.Errorf("the answer %q: stderr = %q, want %q in it", stdin, stderr, part)
			}
		}
		if (status == 0) != ok || (callAt(mac.Calls, " -X DELETE ") >= 0) != ok {
			t.Errorf("the answer %q: status = %d, calls %q", stdin, status, mac.Calls)
		}
	}
}

// A secrets key under another label, as a host whose hostname changed holds it, leaves that label on a
// yes alone.
func TestSecretsAddNamesTheLabelThatLosesTheSecretsKey(t *testing.T) {
	files := heldBy(labRecipient)
	files[secrets.ProfileFile("ws-b")] = strings.Replace(files[secrets.ProfileFile("ws-a")], "ws-a =", "ws-b =", 1)
	delete(files, secrets.ProfileFile("ws-a"))
	p, mac := addFixture(files)
	status, _, stderr := addWs(p, "yes\nno\n", "lab")
	if want := "leaves the label ws-b in fnox.ws-b.toml"; status != 1 || !strings.Contains(stderr, want) ||
		touchedSecrets(mac) {
		t.Errorf("status = %d, secrets touched = %v, stderr = %q; want 1 and %q", status, touchedSecrets(mac),
			stderr, want)
	}
}

// A pipe answers for nobody: with no terminal, add asks nothing and refuses.
func TestSecretsAddAsksAtATerminalAlone(t *testing.T) {
	p, mac := addFixture(nil)
	p.Console = &clitest.Console{}
	status, _, stderr := addWs(p, "yes\nyes\n", "lab")
	if status != 1 || !strings.Contains(stderr, "no terminal") || strings.Contains(stderr, "(yes/no)") ||
		touchedSecrets(mac) {
		t.Errorf("the secrets key: status = %d, secrets touched = %v, stderr = %q", status, touchedSecrets(mac), stderr)
	}
	p, mac = addFixture(nil)
	p.Console = &clitest.Console{}
	scannable(mac, "lab")
	status, _, stderr = addWs(p, "yes\nyes\n", "lab")
	if _, ok := mac.Machine.Files[knownHosts]; status != 1 || !strings.Contains(stderr, "no terminal") || ok {
		t.Errorf("the host key: status = %d, known_hosts written = %v, stderr = %q", status, ok, stderr)
	}
}
