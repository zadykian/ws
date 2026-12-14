package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
	"github.com/zadykian/ws/macos/values"
)

// labKeys is lab's file with the VPN's keys; its hostname is ws-a.
var labKeys = values.Text("WS_SLOT", "1", "WS_IKEWARD_DNS", "10.20.0.53", "WS_IKEWARD_DOMAINS", "corp.test",
	"WS_IKEWARD_FLOORS", "10.20.0.0/16 10.30.0.0/16")

// fnoxGet is the line of fnox get of name in ws-a's profile, in mac's clone.
func fnoxGet(mac *secretstest.Mac, name string) string {
	return "env -u FNOX_AGE_KEY -u FNOX_PROFILE PATH=/usr/local/bin FNOX_AGE_KEY_FILE=" + fnoxKeyFile +
		` sh -c cd "$1" && shift && exec "$@" sh ` + mac.Dir + " fnox -P ws-a get " + name
}

func rooted(calls []string) bool {
	return slices.ContainsFunc(calls, func(c string) bool { return strings.HasPrefix(c, "root ") })
}

// Each failure stops before the profile is opened, and names what to do.
func TestVPNInstallRefusesAndSaysWhatToDo(t *testing.T) {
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
		}, args: []string{"--server", "lab"}, reads: "or leave out --server"},
		"no fnox key file": {set: func(p enginecli.Env, mac *secretstest.Mac) enginecli.Env {
			delete(mac.Machine.Files, fnoxKeyFile)
			return p
		}, reads: "run ws macos secrets init, then ws macos secrets add lab"},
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
	} {
		p, mac := vpnFixture(t)
		status, _, stderr := runWs(tt.set(p, mac), append([]string{"macos", "vpn", "install"}, tt.args...)...)
		if status == 0 || !strings.Contains(stderr, tt.reads) || callAt(mac.Calls, "open ") >= 0 || rooted(mac.Calls) {
			t.Errorf("%s: status %d, stderr %q, calls %q; want a refusal naming %q before the open", name, status,
				stderr, mac.Calls, tt.reads)
		}
	}
}

// Each fnox get is a process of its own, so the Nano asks its PIN for each: the help says so.
func TestVPNInstallHelpSaysEachReadAsksThePIN(t *testing.T) {
	long := newVPNInstallCmd(enginecli.Env{}, new(string)).Long
	if strings.Contains(long, "PIN once") || !strings.Contains(long, "asks its PIN and a touch for each") {
		t.Errorf("the help says %q, want the PIN asked for each read", long)
	}
}
