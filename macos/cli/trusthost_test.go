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

// scanLab scans lab at 192.0.2.7:22022, where ssh reaches host.lab.
const scanLab = "ssh-keyscan -t ed25519 -p 22022 192.0.2.7"

// offers has lab answer a scan with key.
func offers(m *secretstest.Mac, key string) {
	m.Results["ssh -G host.lab"] = effecttest.Result{Out: []byte("user ada\nhostname 192.0.2.7\nport 22022\n")}
	m.Results[scanLab] = effecttest.Result{Out: []byte("# 192.0.2.7:22022 SSH-2.0-OpenSSH\n[192.0.2.7]:22022 " + key + "\n")}
	m.Results["ssh-keygen -l -f -"] = effecttest.Result{Out: []byte(fingerprint + "\n")}
}

// scannable takes lab out of known_hosts.
func scannable(m *secretstest.Mac) { delete(m.Machine.Files, knownHosts) }

// reinstalled has lab offer another key than known_hosts holds, beside a line of its guest main.
func reinstalled(m *secretstest.Mac) {
	offers(m, newerKey)
	holdsAlone(m.Machine, "host.lab", "main.lab")
}

// The console's fingerprint and the address that ssh reaches stand in the question. A yes drops the
// line that an older guest left, and records the key under the name that ssh logs in by.
func TestEnrollScansAndRecordsTheKeyOnYes(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t)
	older := "main.lab " + olderKey + "\n"
	mac.Machine.Files[knownHosts] = []byte(older)
	holdsAlone(mac.Machine, "main.lab")
	status, _, stderr := enrollWs(p, "yes\n")
	if status != 0 || callAt(mac.Calls, sealLine) < 0 {
		t.Fatalf("status = %d, stderr = %q, calls %q; want the fleet key sent", status, stderr, mac.Calls)
	}
	drop, record := callAt(mac.Calls, dropLine("main.lab")), callAt(mac.Calls, "atomic "+knownHosts)
	if got := string(mac.Machine.Files[knownHosts]); drop < 0 || record < drop || got != older+"host.lab "+labKey+"\n" {
		t.Errorf("known_hosts holds %q after %q, want main.lab dropped, then lab's line", got, mac.Calls)
	}
	if !strings.Contains(stderr, knownHosts+" holds no host key of lab.") || !strings.Contains(stderr, fingerprint) || !strings.Contains(stderr, "192.0.2.7:22022") {
		t.Errorf("stderr %q lacks the fingerprint and the address", stderr)
	}
}

// A reinstalled host offers another key. A yes drops each older key of the host and its guests, then
// records the new one, before the first login.
func TestEnrollReplacesAChangedHostKeyOnYes(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t)
	reinstalled(mac)
	status, _, stderr := enrollWs(p, "yes\n")
	if status != 0 || strings.Count(stderr, "(yes/no)") != 1 {
		t.Fatalf("status = %d, stderr = %q; want 0 after one question", status, stderr)
	}
	for _, part := range []string{"The host key of lab is not the one that " + knownHosts + " holds", fingerprint, "192.0.2.7:22022"} {
		if !strings.Contains(stderr, part) {
			t.Errorf("stderr %q lacks %q", stderr, part)
		}
	}
	at := -1
	for _, part := range []string{dropLine("host.lab"), dropLine("main.lab"), "atomic " + knownHosts, bootLine} {
		i := callAt(mac.Calls, part)
		if i <= at {
			t.Fatalf("%q comes at %d, after %d, in\n%q", part, i, at, mac.Calls)
		}
		at = i
	}
	if got := string(mac.Machine.Files[knownHosts]); !strings.HasSuffix(got, "\nhost.lab "+newerKey+"\n") {
		t.Errorf("known_hosts holds %q, want lab's new line", got)
	}
}

// A host that gives no key to the scan keeps the known one, and a line says that the scan failed.
func TestEnrollGoesOnWithTheKnownKeyWhereTheScanFails(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t)
	mac.Results[scanLab] = effecttest.Result{Err: effecttest.ExitError(1)}
	status, _, stderr := enrollWs(p, "")
	if status != 0 || strings.Contains(stderr, "(yes/no)") || callAt(mac.Calls, "ssh-keygen -R") >= 0 {
		t.Errorf("status = %d, stderr = %q, calls %q; want the run with no question and no key dropped", status, stderr, mac.Calls)
	}
	if want := "ssh-keyscan cannot read the host key at 192.0.2.7:22022: exit status 1: enroll goes on with the host key of lab that " +
		knownHosts + " holds."; !strings.Contains(stderr, want) {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
	p, mac, _, _ = enrollFixture(t)
	scannable(mac)
	mac.Results[scanLab] = effecttest.Result{Err: effecttest.ExitError(1)}
	status, _, stderr = enrollWs(p, "")
	if status != 1 || !strings.Contains(stderr, "ssh-keyscan cannot read the host key at 192.0.2.7:22022") || callAt(mac.Calls, bootLine) >= 0 {
		t.Errorf("with no known key: status = %d, stderr = %q; want the scan's failure and no login", status, stderr)
	}
}

// A known_hosts that is a link stays the maintainer's: a yes changes nothing there, and enroll stops
// with the lines to delete and the line to append.
func TestEnrollLeavesAKnownHostsThatIsALink(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t)
	reinstalled(mac)
	mac.Links[knownHosts] = "/d/known_hosts"
	mac.Machine.Files["/d/known_hosts"] = mac.Machine.Files[knownHosts]
	status, _, stderr := enrollWs(p, "yes\n")
	if want := knownHosts + " is a link to /d/known_hosts: delete the lines of host.lab and of its guests, GUEST.lab, there, " +
		"append the line host.lab " + newerKey + ", then enroll again"; status != 1 || !strings.Contains(stderr, want) {
		t.Errorf("status = %d, stderr = %q; want 1 and %q", status, stderr, want)
	}
	for _, part := range []string{"ssh-keygen -R", "atomic ", "write ", bootLine} {
		if callAt(mac.Calls, part) >= 0 {
			t.Errorf("calls %q hold %q, want no write and no login", mac.Calls, part)
		}
	}
}

// Where ssh-keygen cannot drop an older key, enroll stops before any login and names the way on.
func TestEnrollStopsWhereAnOlderKeyStays(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t)
	reinstalled(mac)
	mac.Results[dropLine("host.lab")] = effecttest.Result{Err: effecttest.ExitError(1)}
	status, _, stderr := enrollWs(p, "yes\n")
	if status != 1 || !strings.Contains(stderr, "cannot drop host.lab from "+knownHosts) || !strings.HasSuffix(stderr, ": enroll again\n") {
		t.Errorf("status = %d, stderr = %q; want 1, the failed drop and enroll named again", status, stderr)
	}
	if callAt(mac.Calls, "atomic "+knownHosts) >= 0 || callAt(mac.Calls, bootLine) >= 0 {
		t.Errorf("calls %q, want no key recorded and no login", mac.Calls)
	}
}

// A no, and an input that ends with no answer, write nothing and run nothing on the host.
func TestEnrollStopsWhereTheFingerprintDiffers(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for name, set := range map[string]func(*secretstest.Mac){"no known key": scannable, "another known key": reinstalled} {
		for _, stdin := range []string{"no\n", "y\n", ""} {
			p, mac, _, _ := enrollFixture(t)
			set(mac)
			before := string(mac.Machine.Files[knownHosts])
			status, _, stderr := enrollWs(p, stdin)
			if status != 1 || !strings.Contains(stderr, "nothing changed") {
				t.Errorf("%s, the answer %q: status = %d, stderr = %q", name, stdin, status, stderr)
			}
			if got := string(mac.Machine.Files[knownHosts]); got != before || callAt(mac.Calls, "ssh-keygen -R") >= 0 ||
				cloned(mac.Calls) || callAt(mac.Calls, "ssh host.lab") >= 0 {
				t.Errorf("%s, the answer %q changed known_hosts, cloned or logged in: %q", name, stdin, mac.Calls)
			}
		}
	}
}

// A rebuilt host has a new host key, and its older deploy key stands under its title. Each question
// takes a line of its own, so a no to the second keeps the deploy key.
func TestEnrollAsksAboutTheHostKeyThenTheDeployKey(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for stdin, want := range map[string]int{"yes\nyes\n": 0, "yes\nno\n": 1} {
		p, mac, _, _ := enrollFixture(t)
		scannable(mac)
		mac.Keys = []secrets.DeployKey{{ID: 7, Title: "lab", Key: olderDeploy, ReadOnly: true}}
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
	for _, c := range []struct {
		name string
		set  func(*secretstest.Mac)
	}{
		{"the host key", scannable},
		{"the host key", reinstalled},
		{"the deploy key", func(mac *secretstest.Mac) {
			mac.Keys = []secrets.DeployKey{{ID: 7, Title: "lab", Key: olderDeploy, ReadOnly: true}}
		}},
	} {
		name := c.name
		p, mac, _, _ := enrollFixture(t)
		p.Console = &clitest.Console{}
		c.set(mac)
		before := string(mac.Machine.Files[knownHosts])
		status, _, stderr := enrollWs(p, "yes\n")
		if status != 1 || !strings.Contains(stderr, "no terminal to ask on about "+name+" of lab") || strings.Contains(stderr, "(yes/no)") {
			t.Errorf("%s: status = %d, stderr = %q; want a refusal and no question", name, status, stderr)
		}
		if got := string(mac.Machine.Files[knownHosts]); got != before || callAt(mac.Calls, "ssh-keygen -R") >= 0 ||
			callAt(mac.Calls, " -X ") >= 0 || callAt(mac.Calls, sealLine) >= 0 {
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
		{"another hostname", hostnameLine, `the hostname of lab is "ws-a": run hostnamectl hostname lab on the host, then enroll again`,
			effecttest.Result{Out: []byte("ws-a\n")}},
		{"lab's name with a domain", hostnameLine, `the hostname of lab is "lab.lan": run hostnamectl`,
			effecttest.Result{Out: []byte("lab.lan\n")}},
		{"a hostname that ssh cannot read", hostnameLine, "cannot read the hostname of lab by ssh: exit status 255: enroll again",
			effecttest.Result{Err: errors.New("exit status 255")}},
		{"no deploy key", deployLine, "lab holds no /var/lib/ws/keys/host/deploy.pub: run ws ubuntu host setup there first",
			effecttest.Result{Err: effecttest.ExitError(1)}},
		{"a host that ssh cannot reach", deployLine, "cannot read /var/lib/ws/keys/host/deploy.pub of lab by ssh",
			effecttest.Result{Err: effecttest.ExitError(255)}},
	} {
		p, mac, _, _ := enrollFixture(t)
		mac.Results[c.line] = c.answer
		status, _, stderr := enrollWs(p, "")
		if status != 1 || !strings.Contains(stderr, c.want) || callAt(mac.Calls, " -X ") >= 0 ||
			(callAt(mac.Calls, firstFollow) >= 0) != (c.line == deployLine) {
			t.Errorf("%s: status = %d, stderr = %q, calls %q; want 1, %q, and no setup under a wrong hostname", c.name, status, stderr,
				mac.Calls, c.want)
		}
	}
}
