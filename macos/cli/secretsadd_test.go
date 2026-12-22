package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/agekey"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

// The host lab, whose hostname is ws-a, and the lines that ws macos secrets add lab runs.
const (
	labKey         = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILab"
	olderKey       = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOld"
	labRecipient   = "age1seckeywsaqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq"
	olderRecipient = "age1seckeywsaprevqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq"
	labDeploy      = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYLab"
	fnoxKeyFile    = "/h/.config/fnox/age.txt"
	knownHosts     = "/h/.ssh/known_hosts"
	findLab        = "ssh-keygen -F host.lab -f " + knownHosts
	hostnameLine   = "ssh host.lab hostname"
	pubLine        = "ssh host.lab cat /var/lib/ws/secrets-key/secrets-key.pub"
	deployLine     = "ssh host.lab cat /var/lib/ws/keys/host/deploy.pub"
	keysLine       = secrets.GH + " api --paginate repos/o/n/keys"
	postLine       = secrets.GH + " api -X POST repos/o/n/keys -f title=ws-a -f key=" + labDeploy + " -F read_only=true"
	sealed         = "fnox-age-batch-v1:c2VhbGVk"
	fingerprint    = "256 SHA256:Zm9yIHRoZSB0ZXN0 no comment (ED25519)"
)

// sharedText is fnox.toml as init leaves it, with one value.
const sharedText = `root = true
if_missing = "error"

[providers.age]
type = "age"

[providers.age.recipients]
nano = "age1yubikey1qnano"
backup = "age1qbackup"
fleet = "age1qfleet"

[secrets]
S1 = { provider = "age", value = "` + sealed + `" }
`

// noFleetText is sharedText once the recipient fleet is dropped by hand, before init makes a new one.
var noFleetText = strings.Replace(sharedText, "fleet = \"age1qfleet\"\n", "", 1)

// addFixture is lab on a Mac that ran init, with its fnox key file and lab's key in known_hosts, and
// lab's secrets key and deploy key on lab. add and enroll run at a terminal. The secrets repository holds files, or
// fnox.toml alone where files is nil.
func addFixture(files map[string]string) (enginecli.Env, *secretstest.Mac) {
	m := effecttest.NewMachine()
	oneServer(m)
	m.Files["/etc/ws/servers/lab/values.yml"] = []byte(slotted("1"))
	m.Dirs["/etc/ws/servers/lab"] = 0o755
	m.Files[fnoxKeyFile] = []byte("AGE-PLUGIN-YUBIKEY-1QQQ\n")
	m.Files[knownHosts] = []byte("host.srv ssh-ed25519 AAAA\nhost.lab " + labKey + "\n")
	m.Results[findLab] = effecttest.Result{Out: []byte("# Host host.lab found: line 2\nhost.lab " + labKey + "\n")}
	m.Results[hostnameLine] = effecttest.Result{Out: []byte("ws-a\n")}
	m.Results[pubLine] = effecttest.Result{Out: []byte(labRecipient + "\n")}
	m.Results[deployLine] = effecttest.Result{Out: []byte(labDeploy + " deploy\n")}
	if files == nil {
		files = map[string]string{secrets.SharedFile: sharedText}
	}
	mac := secretstest.New(m, files)
	p := withEnv(fakeProcess(), map[string]string{"HOME": "/h"})
	p.Machine = mac
	p.Console = &clitest.Console{Terminal: true}
	return p, mac
}

// heldBy is the repository's files once key is ws-a's recipient, ws-a's profile holding a value.
// key is a secrets key, or a guest's host key that the tables still hold.
func heldBy(key string) map[string]string {
	return map[string]string{secrets.SharedFile: sharedText, secrets.ProfileFile("ws-a"): `[providers.host]
type = "age"

[providers.host.recipients]
nano = "age1yubikey1qnano"
backup = "age1qbackup"
ws-a = "` + key + `"

[secrets]
A1 = { provider = "host", value = "` + sealed + `" }
`}
}

func addWs(p enginecli.Env, stdin string, args ...string) (status int, stdout, stderr string) {
	return clitest.Run(p, []*cobra.Command{Command(p)}, stdin,
		append([]string{"macos", "secrets", "add"}, args...)...)
}

// callAt is the index of the first call that holds part, or -1.
func callAt(calls []string, part string) int {
	return slices.IndexFunc(calls, func(c string) bool { return strings.Contains(c, part) })
}

func cloned(calls []string) bool { return callAt(calls, " git clone ") >= 0 }

// add needs no admin rights of gh's, and runs nothing on the host: its timer or enroll runs the
// setup.
func TestSecretsAddLandsTheProfileAndRunsNothing(t *testing.T) {
	t.Parallel()
	p, mac := addFixture(nil)
	status, stdout, stderr := addWs(p, "yes\n", "lab")
	if status != 0 {
		t.Fatalf("add lab: status = %d, stderr = %q", status, stderr)
	}
	at := -1
	for _, part := range []string{findLab, hostnameLine, pubLine, secrets.GH + " pr merge"} {
		i := callAt(mac.Calls, part)
		if i <= at {
			t.Fatalf("%q comes at %d, after %d, in\n%q", part, i, at, mac.Calls)
		}
		at = i
	}
	for _, part := range []string{keysLine, deployLine, "ssh -t ", "systemctl"} {
		if callAt(mac.Calls, part) >= 0 {
			t.Errorf("add ran %q: %q", part, mac.Calls)
		}
	}
	if !strings.Contains(mac.Files()["fnox.ws-a.toml"], labRecipient) || !strings.Contains(stdout, secretstest.Pull) ||
		!strings.Contains(stdout, "then run ws macos servers enroll --server lab, which runs the setup") {
		t.Errorf("add left the profile %q and printed %q, want lab's secrets key there, the link and enroll", mac.Files(), stdout)
	}
	// The line that the host's setup prints last, which the user compares at its console.
	if line := "secrets key: " + labRecipient + " " + agekey.Fingerprint(labRecipient); !strings.Contains(stderr, line) {
		t.Errorf("stderr = %q, want the secrets key's line %q", stderr, line)
	}
}

// scannable takes lab out of known_hosts, and has ssh reach it at 192.0.2.7:22022 by target.
func scannable(m *secretstest.Mac, target string) {
	delete(m.Machine.Files, knownHosts)
	m.Results["ssh -G "+target] = effecttest.Result{Out: []byte("user ada\nhostname 192.0.2.7\nport 22022\n")}
	m.Results["ssh-keyscan -t ed25519 -p 22022 192.0.2.7"] = effecttest.Result{
		Out: []byte("# 192.0.2.7:22022 SSH-2.0-OpenSSH\n[192.0.2.7]:22022 " + labKey + "\n")}
	m.Results["ssh-keygen -l -f -"] = effecttest.Result{Out: []byte(fingerprint + "\n")}
}

func TestSecretsAddScansAndRecordsTheKeyOnYes(t *testing.T) {
	t.Parallel()
	p, mac := addFixture(nil)
	scannable(mac, "host.lab")
	status, _, stderr := addWs(p, "yes\nyes\n", "lab")
	if status != 0 {
		t.Fatalf("add lab: status = %d, stderr = %q", status, stderr)
	}
	if got := string(mac.Machine.Files[knownHosts]); got != "host.lab "+labKey+"\n" {
		t.Errorf("known_hosts holds %q, want lab's line", got)
	}
	if !strings.Contains(stderr, fingerprint) || !strings.Contains(stderr, "192.0.2.7:22022") {
		t.Errorf("stderr %q lacks the fingerprint and the address", stderr)
	}
}

func TestSecretsAddGoesDirectWithAnAddress(t *testing.T) {
	t.Parallel()
	p, mac := addFixture(nil)
	target := "-o HostName=192.0.2.7 -o Port=22022 host.lab"
	scannable(mac, target)
	mac.Results["ssh "+target+" hostname"] = effecttest.Result{Out: []byte("ws-a\n")}
	mac.Results[strings.Replace(pubLine, "ssh host.lab", "ssh "+target, 1)] = mac.Results[pubLine]
	status, _, stderr := addWs(p, "yes\nyes\n", "lab", "--address", "192.0.2.7", "--port", "22022")
	if status != 0 {
		t.Fatalf("add with an address: status = %d, stderr = %q", status, stderr)
	}
	for _, line := range []string{"ssh -G " + target, "ssh-keyscan -t ed25519 -p 22022 192.0.2.7",
		"ssh " + target + " hostname", "ssh " + target + " cat /var/lib/ws/secrets-key/secrets-key.pub"} {
		if !slices.Contains(mac.Calls, "run "+line) {
			t.Errorf("calls lack %q:\n%q", line, mac.Calls)
		}
	}
}

// An address alone is the host's own, at port 22: the Mac's ssh config sets host.NAME's port to the
// router's public one.
func TestSSHTargetTakesPort22WithAnAddressAlone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		address string
		port    int
		want    string
	}{
		{"", 0, "host.lab"},
		{"192.0.2.7", 0, "-o HostName=192.0.2.7 -o Port=22 host.lab"},
		{"192.0.2.7", 22022, "-o HostName=192.0.2.7 -o Port=22022 host.lab"},
		{"", 2222, "-o Port=2222 host.lab"},
	} {
		if got := strings.Join(sshTarget("host.lab", c.address, c.port), " "); got != c.want {
			t.Errorf("sshTarget(%q, %d) = %q, want %q", c.address, c.port, got, c.want)
		}
	}
}

func TestSecretsAddStopsWhereTheFingerprintDiffers(t *testing.T) {
	t.Parallel()
	for _, stdin := range []string{"no\n", ""} {
		p, mac := addFixture(nil)
		scannable(mac, "host.lab")
		status, _, stderr := addWs(p, stdin, "lab")
		if status != 1 || !strings.Contains(stderr, "nothing changed") {
			t.Errorf("the answer %q: status = %d, stderr = %q", stdin, status, stderr)
		}
		if _, ok := mac.Machine.Files[knownHosts]; ok || cloned(mac.Calls) {
			t.Errorf("the answer %q wrote known_hosts or cloned: %q", stdin, mac.Calls)
		}
	}
}

func TestSecretsAddOpensNoPullRequestWhereNothingChanged(t *testing.T) {
	t.Parallel()
	p, mac := addFixture(heldBy(labRecipient))
	status, stdout, stderr := addWs(p, "", "lab")
	if status != 0 || !strings.Contains(stdout, "the secrets already hold the secrets key of ws-a") ||
		strings.Contains(stderr, "(yes/no)") {
		t.Fatalf("add of a key in place: status = %d, stdout = %q, stderr = %q", status, stdout, stderr)
	}
	if len(mac.Fnoxed()) != 0 || len(mac.Landed()) != 0 {
		t.Errorf("add of a key in place ran fnox or landed: %q", mac.Calls)
	}
}

func TestSecretsAddRefuses(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, want string
		args       []string
		set        func(p *enginecli.Env, m *secretstest.Mac)
	}{
		{"root", "not root", nil, func(p *enginecli.Env, _ *secretstest.Mac) { p.Euid = 0 }},
		{"a server flag", "the server's name alone", []string{"--server", "srv"}, nil},
		{"a bad port", "is not a port", []string{"--port", "70000"}, nil},
		{"no fnox key file", "secrets init first", nil,
			func(_ *enginecli.Env, m *secretstest.Mac) { delete(m.Machine.Files, fnoxKeyFile) }},
		{"a dotted hostname", "one label", nil, func(_ *enginecli.Env, m *secretstest.Mac) {
			m.Results[hostnameLine] = effecttest.Result{Out: []byte("ws.lan\n")}
		}},
		{"a label's hostname", "one label", nil, func(_ *enginecli.Env, m *secretstest.Mac) {
			m.Results[hostnameLine] = effecttest.Result{Out: []byte("nano\n")}
		}},
		{"a host key that ssh refuses", "run ssh-keygen -R host.lab, then run the command again", nil,
			func(_ *enginecli.Env, m *secretstest.Mac) {
				m.Results[hostnameLine] = effecttest.Result{Err: errors.New("exit status 255")}
			}},
		{"a secrets key of another form", "secrets-key.pub holds no age recipient: run ws ubuntu host setup there", nil,
			func(_ *enginecli.Env, m *secretstest.Mac) {
				m.Results[pubLine] = effecttest.Result{Out: []byte(labKey + "\n")}
			}},
		{"a host that ssh cannot reach", "cannot read /var/lib/ws/secrets-key/secrets-key.pub of lab by ssh", nil,
			func(_ *enginecli.Env, m *secretstest.Mac) {
				m.Results[pubLine] = effecttest.Result{Err: errors.New("exit status 255")}
			}},
	} {
		p, mac := addFixture(nil)
		if c.set != nil {
			c.set(&p, mac)
		}
		status, _, stderr := addWs(p, "", append([]string{"lab"}, c.args...)...)
		touched := cloned(mac.Calls) || callAt(mac.Calls, keysLine) >= 0 || len(mac.Fnoxed()) > 0
		if status != 1 || !strings.Contains(stderr, c.want) || touched {
			t.Errorf("%s: status = %d, stderr = %q, secrets touched = %v; want 1 and %q", c.name, status, stderr,
				touched, c.want)
		}
	}
	for name, want := range map[string]string{"Lab": "not a server's name", "hub": "no server named hub"} {
		p, mac := addFixture(nil)
		if status, _, stderr := addWs(p, "", name); status != 1 || !strings.Contains(stderr, want) || cloned(mac.Calls) {
			t.Errorf("add %s: status = %d, stderr = %q; want 1 and %q", name, status, stderr, want)
		}
	}
}

// fnox prints a plain value, as where it passes and where it fails, and ws passes none of it on.
func TestSecretsAddKeepsTheValuesOutOfItsOutput(t *testing.T) {
	t.Parallel()
	for _, fail := range []error{nil, errors.New("exit status 1")} {
		p, mac := addFixture(heldBy(olderRecipient))
		mac.FnoxErr = fail
		status, stdout, stderr := addWs(p, "yes\nyes\n", "lab")
		if (status != 0) != (fail != nil) || len(mac.Fnoxed()) == 0 {
			t.Fatalf("add lab, fnox failing with %v: status = %d, stderr = %q", fail, status, stderr)
		}
		for where, text := range map[string]string{"stdout": stdout, "stderr": stderr,
			"the calls": strings.Join(mac.Calls, "\n"), "the inputs": strings.Join(mac.Inputs, "\n")} {
			if strings.Contains(text, secretstest.Plain) || strings.Contains(text, "c2VhbGVk") {
				t.Errorf("fnox failing with %v: %s hold a value: %q", fail, where, text)
			}
		}
	}
}
