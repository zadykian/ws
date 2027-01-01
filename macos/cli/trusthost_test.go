package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

// scannable takes lab out of known_hosts, and has ssh reach host.lab at 192.0.2.7:22022.
func scannable(m *secretstest.Mac) {
	delete(m.Machine.Files, knownHosts)
	m.Results["ssh -G host.lab"] = effecttest.Result{Out: []byte("user ada\nhostname 192.0.2.7\nport 22022\n")}
	m.Results["ssh-keyscan -t ed25519 -p 22022 192.0.2.7"] = effecttest.Result{
		Out: []byte("# 192.0.2.7:22022 SSH-2.0-OpenSSH\n[192.0.2.7]:22022 " + labKey + "\n")}
	m.Results["ssh-keygen -l -f -"] = effecttest.Result{Out: []byte(fingerprint + "\n")}
}

// The console's fingerprint and the address that ssh reaches stand in the question, and a yes records
// the key under the name that ssh logs in by.
func TestEnrollScansAndRecordsTheKeyOnYes(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t)
	scannable(mac)
	status, _, stderr := enrollWs(p, "yes\n")
	if status != 0 || callAt(mac.Calls, sealLine) < 0 {
		t.Fatalf("status = %d, stderr = %q, calls %q; want the fleet key sent", status, stderr, mac.Calls)
	}
	if got := string(mac.Machine.Files[knownHosts]); got != "host.lab "+labKey+"\n" {
		t.Errorf("known_hosts holds %q, want lab's line", got)
	}
	if !strings.Contains(stderr, fingerprint) || !strings.Contains(stderr, "192.0.2.7:22022") {
		t.Errorf("stderr %q lacks the fingerprint and the address", stderr)
	}
}

// A no, and an input that ends with no answer, write nothing and run nothing on the host.
func TestEnrollStopsWhereTheFingerprintDiffers(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for _, stdin := range []string{"no\n", ""} {
		p, mac, _, _ := enrollFixture(t)
		scannable(mac)
		status, _, stderr := enrollWs(p, stdin)
		if status != 1 || !strings.Contains(stderr, "nothing changed") {
			t.Errorf("the answer %q: status = %d, stderr = %q", stdin, status, stderr)
		}
		if _, ok := mac.Machine.Files[knownHosts]; ok || cloned(mac.Calls) || callAt(mac.Calls, "ssh host.lab") >= 0 {
			t.Errorf("the answer %q wrote known_hosts, cloned or logged in: %q", stdin, mac.Calls)
		}
	}
}

// A rebuilt host has a new host key, and its older deploy key stands under its title. Each question
// takes a line of its own, so a no to the second keeps the deploy key.
func TestEnrollAsksAboutTheHostKeyThenTheDeployKey(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for stdin, want := range map[string]int{"yes\nyes\n": 0, "yes\nno\n": 1} {
		p, mac, _, _ := enrollFixture(t)
		scannable(mac)
		mac.Keys = []secrets.DeployKey{{ID: 7, Title: "ws-a", Key: olderDeploy, ReadOnly: true}}
		status, _, stderr := enrollWs(p, stdin)
		if status != want || strings.Count(stderr, "(yes/no)") != 2 {
			t.Errorf("the answers %q: status = %d, stderr = %q; want %d after two questions", stdin, status, stderr, want)
		}
		if got := string(mac.Machine.Files[knownHosts]); got != "host.lab "+labKey+"\n" {
			t.Errorf("the answers %q: known_hosts holds %q, want lab's line", stdin, got)
		}
		taken := want == 0
		if (callAt(mac.Calls, " -X DELETE ") >= 0) != taken || (callAt(mac.Calls, sealLine) >= 0) != taken {
			t.Errorf("the answers %q: calls %q, want the deploy key taken and the fleet key sent: %v", stdin, mac.Calls, taken)
		}
	}
}

// A pipe answers for nobody: with no terminal, enroll asks nothing and refuses, at the host's key and
// at a deploy key that it would take.
func TestEnrollAsksAtATerminalAlone(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for name, set := range map[string]func(*secretstest.Mac){
		"the host key": func(mac *secretstest.Mac) { scannable(mac) },
		"the deploy key": func(mac *secretstest.Mac) {
			mac.Keys = []secrets.DeployKey{{ID: 7, Title: "ws-a", Key: olderDeploy, ReadOnly: true}}
		},
	} {
		p, mac, _, _ := enrollFixture(t)
		p.Console = &clitest.Console{}
		set(mac)
		before := string(mac.Machine.Files[knownHosts])
		status, _, stderr := enrollWs(p, "yes\n")
		if status != 1 || !strings.Contains(stderr, "no terminal to ask on about "+name+" of lab") || strings.Contains(stderr, "(yes/no)") {
			t.Errorf("%s: status = %d, stderr = %q; want a refusal and no question", name, status, stderr)
		}
		if got := string(mac.Machine.Files[knownHosts]); got != before || callAt(mac.Calls, " -X ") >= 0 || callAt(mac.Calls, sealLine) >= 0 {
			t.Errorf("%s: known_hosts holds %q and the calls are %q, want no change", name, got, mac.Calls)
		}
	}
}

// Each of these stops enroll at its reads of the host, before the secrets are cloned.
func TestEnrollRefusesWhatTheHostAnswers(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for _, c := range []struct {
		name, line, want string
		answer           effecttest.Result
	}{
		{"a dotted hostname", hostnameLine, "one label", effecttest.Result{Out: []byte("ws.lan\n")}},
		{"a hostname that ends in -", hostnameLine, "one label", effecttest.Result{Out: []byte("lab-\n")}},
		{"a host key that ssh refuses", hostnameLine, "run ssh-keygen -R host.lab, then run the command again",
			effecttest.Result{Err: errors.New("exit status 255")}},
		{"no deploy key", deployLine, "lab holds no /var/lib/ws/keys/host/deploy.pub: run ws ubuntu host setup there first",
			effecttest.Result{Err: effecttest.ExitError(1)}},
		{"a host that ssh cannot reach", deployLine, "cannot read /var/lib/ws/keys/host/deploy.pub of lab by ssh",
			effecttest.Result{Err: effecttest.ExitError(255)}},
	} {
		p, mac, _, _ := enrollFixture(t)
		mac.Results[c.line] = c.answer
		status, _, stderr := enrollWs(p, "")
		if status != 1 || !strings.Contains(stderr, c.want) || cloned(mac.Calls) {
			t.Errorf("%s: status = %d, stderr = %q, cloned = %v; want 1 and %q", c.name, status, stderr,
				cloned(mac.Calls), c.want)
		}
	}
}
