package cli

import (
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/macos/roles/ikeward"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
	"github.com/zadykian/ws/macos/values"
)

// The profile of lab, whose hostname is ws-a, and ikeward's install of it.
const (
	vpnPassword   = "the-vpn-password"
	vpnSswan      = `{"uuid": "lab"}`
	ikewardRunDir = "rm -rf -- " + ikeward.RunDir
	ikewardLine   = "/usr/local/sbin/ikeward install --p12 " + ikeward.RunDir + "/lab.p12 --sswan " + ikeward.RunDir +
		"/lab.sswan --dns 10.20.0.53 --domain=corp.test --floor=10.20.0.0/16 --floor=10.30.0.0/16"
)

// labKeys are lab's values with ikeward's keys.
var labKeys = values.Text("WS_SLOT", "1", "WS_IKEWARD_DNS", "10.20.0.53", "WS_IKEWARD_DOMAINS", "corp.test",
	"WS_IKEWARD_FLOORS", "10.20.0.0/16 10.30.0.0/16")

// fnoxGet is the line of fnox get of name in ws-a's profile, in mac's clone.
func fnoxGet(mac *secretstest.Mac, name string) string {
	return "env -u FNOX_AGE_KEY -u FNOX_PROFILE PATH=/usr/local/bin FNOX_AGE_KEY_FILE=" + fnoxKeyFile +
		` sh -c cd "$1" && shift && exec "$@" sh ` + mac.Dir + " fnox -P ws-a get " + name
}

// ikewardFixture is lab with ikeward's keys, its host key ws-a's recipient, and the profile in its
// secrets, on a Mac with setup's ikeward and swanctl. ikeward's install of it passes, and the run
// directory's removal leaves the files in place.
func ikewardFixture() (enginecli.Env, *secretstest.Mac) {
	p, mac := addFixture(heldBy(labKey))
	mac.Machine.Files["/etc/ws/servers/lab/values.yml"] = []byte(labKeys)
	for _, tool := range []string{ikewardinstall.Binary, ikeward.Swanctl} {
		mac.Machine.Files[tool] = []byte("tool")
	}
	for name, value := range map[string]string{"WS_IKEWARD_P12": base64.StdEncoding.EncodeToString([]byte("p12 bytes")),
		"WS_IKEWARD_SSWAN": vpnSswan, "WS_IKEWARD_PASSWORD": vpnPassword} {
		mac.Results[fnoxGet(mac, name)] = effecttest.Result{Out: []byte(value + "\n")}
	}
	mac.Results[ikewardRunDir] = effecttest.Result{}
	mac.Results[ikewardLine] = effecttest.Result{Out: []byte("installed\n")}
	return p, mac
}

// ikewardWs runs ws macos ikeward install with args.
func ikewardWs(p enginecli.Env, args ...string) (status int, stdout, stderr string) {
	return clitest.Run(p, []*cobra.Command{Command(p)}, "", append([]string{"macos", "ikeward", "install"}, args...)...)
}

// rooted says whether a call ran as root.
func rooted(calls []string) bool {
	return slices.ContainsFunc(calls, func(c string) bool { return strings.HasPrefix(c, "root ") })
}

func TestIkewardInstallReadsThenInstallsInOrder(t *testing.T) {
	p, mac := ikewardFixture()
	status, stdout, stderr := ikewardWs(p)
	if status != 0 {
		t.Fatalf("install: status = %d, stderr = %q", status, stderr)
	}
	at := -1
	for _, part := range []string{" git clone ", "terminal " + fnoxGet(mac, "WS_IKEWARD_P12"),
		"terminal " + fnoxGet(mac, "WS_IKEWARD_SSWAN"), "terminal " + fnoxGet(mac, "WS_IKEWARD_PASSWORD"),
		"root " + ikewardRunDir, "root mkdir -m 700 -- " + ikeward.RunDir, "write root " + ikeward.RunDir + "/lab.p12 600",
		"write root " + ikeward.RunDir + "/lab.sswan 600", "root " + ikewardLine} {
		i := slices.IndexFunc(mac.Calls[at+1:], func(c string) bool { return strings.Contains(c, part) })
		if i < 0 {
			t.Fatalf("%q does not come after %d in\n%q", part, at, mac.Calls)
		}
		at += i + 1
	}
	if last := mac.Calls[len(mac.Calls)-2:]; last[0] != "root "+ikewardRunDir || last[1] != "run rm -rf "+mac.Base {
		t.Errorf("install ends with %q, want the run directory's removal, then the clone's", last)
	}
	if got := string(mac.Machine.Files[ikeward.RunDir+"/lab.p12"]); got != "p12 bytes" || stdout != "installed\n" {
		t.Errorf("the .p12 holds %q and install printed %q; want the decoded bytes and ikeward's output", got, stdout)
	}
	if mac.Machine.Files[ikeward.RunDir+"/lab.sswan"] == nil || callAt(mac.Calls, "ssh lab hostname") >= 0 {
		t.Errorf("calls %q; want lab's .sswan, and ws-a from fnox.toml with no ssh", mac.Calls)
	}
}

func TestIkewardInstallGivesThePasswordOnStandardInputAlone(t *testing.T) {
	p, mac := ikewardFixture()
	mac.Results[ikewardLine] = effecttest.Result{Err: errors.New("exit status 1")}
	_, stdout, stderr := ikewardWs(p)
	if !slices.Equal(mac.Inputs, []string{vpnPassword}) {
		t.Errorf("the inputs are %q, want the password alone", mac.Inputs)
	}
	seen := strings.Join(mac.Calls, "\n") + stdout + stderr
	// The fixture's removal leaves the run directory's files: the .sswan is there by design.
	for path, data := range mac.Machine.Files {
		if !strings.HasPrefix(path, ikeward.RunDir) {
			seen += string(data)
		} else if strings.Contains(string(data), vpnPassword) {
			t.Errorf("the password reached %s", path)
		}
	}
	if strings.Contains(seen, vpnPassword) || strings.Contains(seen, vpnSswan) {
		t.Errorf("a value reached a call, a file of the user's or the output: %q", seen)
	}
}

func TestIkewardInstallPassesDryRun(t *testing.T) {
	p, mac := ikewardFixture()
	mac.Results[ikewardLine+" --dry-run"] = effecttest.Result{}
	if status, _, stderr := ikewardWs(p, "--dry-run"); status != 0 || callAt(mac.Calls, "root "+ikewardLine+" --dry-run") < 0 {
		t.Errorf("install --dry-run: status %d, stderr %q, calls %q; want ikeward's --dry-run", status, stderr, mac.Calls)
	}
}

// Each failure stops before sudo, and names what to do.
func TestIkewardInstallRefusesAndSaysWhatToDo(t *testing.T) {
	for name, tt := range map[string]struct {
		set   func(enginecli.Env, *secretstest.Mac) enginecli.Env
		args  []string
		reads string
	}{
		"no keys": {set: func(p enginecli.Env, mac *secretstest.Mac) enginecli.Env {
			mac.Machine.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text("WS_SLOT", "1"))
			return p
		}, reads: "set them in the file of the server"},
		"a server that holds the keys but is refused": {set: func(p enginecli.Env, mac *secretstest.Mac) enginecli.Env {
			mac.Machine.Files["/etc/ws/servers/lab/values.yml"] = []byte(labKeys + values.Line("WS_NO_SUCH_KEY", "1") + "\n")
			return p
		}, reads: "WS_NO_SUCH_KEY"},
		"a server named without keys": {set: func(p enginecli.Env, mac *secretstest.Mac) enginecli.Env {
			mac.Machine.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text("WS_SLOT", "1"))
			return p
		}, args: []string{"--server", "lab"}, reads: "leave --server out"},
		"no fnox key file": {set: func(p enginecli.Env, mac *secretstest.Mac) enginecli.Env {
			delete(mac.Machine.Files, fnoxKeyFile)
			return p
		}, reads: "run ws macos secrets init first"},
		"an empty input": {set: func(p enginecli.Env, mac *secretstest.Mac) enginecli.Env {
			mac.Results[fnoxGet(mac, "WS_IKEWARD_SSWAN")] = effecttest.Result{Out: []byte("\n")}
			return p
		}, reads: "fnox -P ws-a set WS_IKEWARD_SSWAN --provider host"},
		"a missing input": {set: func(p enginecli.Env, mac *secretstest.Mac) enginecli.Env {
			mac.Results[fnoxGet(mac, "WS_IKEWARD_PASSWORD")] = effecttest.Result{Err: errors.New("exit status 1")}
			return p
		}, reads: "run ws macos secrets init"},
		"a .p12 of no base64": {set: func(p enginecli.Env, mac *secretstest.Mac) enginecli.Env {
			mac.Results[fnoxGet(mac, "WS_IKEWARD_P12")] = effecttest.Result{Out: []byte("not base64!\n")}
			return p
		}, reads: "set it again by fnox -P ws-a set WS_IKEWARD_P12"},
		"root": {set: func(p enginecli.Env, _ *secretstest.Mac) enginecli.Env {
			p.Euid = 0
			return p
		}, reads: "run it as yourself"},
	} {
		p, mac := ikewardFixture()
		status, _, stderr := ikewardWs(tt.set(p, mac), tt.args...)
		if status == 0 || !strings.Contains(stderr, tt.reads) || rooted(mac.Calls) {
			t.Errorf("%s: status %d, stderr %q, root's calls %t; want a refusal naming %q before sudo", name, status,
				stderr, rooted(mac.Calls), tt.reads)
		}
	}
}

// ikeward's own refusal reaches the user, with what to do.
func TestIkewardInstallNamesIkewardsRefusal(t *testing.T) {
	p, mac := ikewardFixture()
	mac.Results[ikewardLine] = effecttest.Result{Err: errors.New("exit status 2: --floor 10.20.0.53/32 is a host")}
	status, _, stderr := ikewardWs(p)
	if status == 0 || !strings.Contains(stderr, "is a host") || !strings.Contains(stderr, "run ws macos ikeward install again") {
		t.Errorf("status %d, stderr %q; want ikeward's refusal and what to do", status, stderr)
	}
}

// Each fnox get is a process of its own, so the Nano asks its PIN for each: the help says so.
func TestIkewardInstallHelpSaysEachReadAsksThePIN(t *testing.T) {
	long := newIkewardInstallCmd(enginecli.Env{}, new(string)).Long
	if strings.Contains(long, "PIN once") || !strings.Contains(long, "asks its PIN and a touch for each") {
		t.Errorf("the help says %q, want the PIN asked for each read", long)
	}
}

// Without setup's ikeward or swanctl, install stops before the clone, a dry run too: the three
// touches would go for nothing.
func TestIkewardInstallNeedsSetupsToolsBeforeTheSecrets(t *testing.T) {
	for _, tool := range []string{ikewardinstall.Binary, ikeward.Swanctl} {
		for _, args := range [][]string{nil, {"--dry-run"}} {
			p, mac := ikewardFixture()
			delete(mac.Machine.Files, tool)
			status, _, stderr := ikewardWs(p, args...)
			if status == 0 || !strings.Contains(stderr, tool+" is missing") || !strings.Contains(stderr, "run ws macos setup") ||
				callAt(mac.Calls, " git clone ") >= 0 || callAt(mac.Calls, "fnox") >= 0 || rooted(mac.Calls) {
				t.Errorf("%s, %q: status %d, stderr %q, calls %q; want a refusal that names setup before the clone",
					tool, args, status, stderr, mac.Calls)
			}
		}
	}
}

// Where ikeward holds a profile, its status comes before any secret: an install while on would
// drop a floor under a daemon's yield.
func TestIkewardInstallAsksTheStatusBeforeTheSecrets(t *testing.T) {
	const statusLine = "/usr/local/sbin/ikeward status"
	p, mac := ikewardFixture()
	mac.Dirs[ikeward.ConfDir] = 0o755
	mac.Results[statusLine] = effecttest.Result{}
	status, _, stderr := ikewardWs(p)
	if status == 0 || !strings.Contains(stderr, "run ws macos ikeward off, then install, then on") ||
		callAt(mac.Calls, " git clone ") >= 0 || callAt(mac.Calls, "fnox") >= 0 {
		t.Errorf("status %d, stderr %q, calls %q; want a refusal before the clone", status, stderr, mac.Calls)
	}

	p, mac = ikewardFixture()
	mac.Dirs[ikeward.ConfDir] = 0o755
	mac.Results[statusLine] = effecttest.Result{Err: exitError(5)}
	status, _, stderr = ikewardWs(p)
	if at := callAt(mac.Calls, "root "+statusLine); status != 0 || at < 0 || at > callAt(mac.Calls, " git clone ") {
		t.Errorf("status %d, stderr %q, calls %q; want the status, then the install", status, stderr, mac.Calls)
	}
}
