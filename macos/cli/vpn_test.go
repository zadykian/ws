package cli

import (
	"encoding/base64"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
	"github.com/zadykian/ws/macos/roles/vpn/vpntest"
)

const (
	vpnDir       = "/t/ws-vpn"
	vpnFile      = vpnDir + "/lab.mobileconfig"
	vpnShown     = "_computerlevel[1] attribute: profileIdentifier: ws.vpn.lab\n"
	vpnRemove    = "profiles remove -identifier ws.vpn.lab"
	vpnNoService = "Available network connection services in the current set (*=enabled):\n"
)

// vpnFixture is lab with the VPN's keys and a fixture's profile in its secrets. The Mac holds no
// VPN profile, and System Settings takes the profile as install opens it.
func vpnFixture(t *testing.T) (enginecli.Env, *secretstest.Mac) {
	t.Helper()
	p, mac := addFixture(heldBy(labKey))
	p = withEnv(p, map[string]string{"HOME": "/h", "TMPDIR": "/t/"})
	mac.Machine.Files["/etc/ws/servers/lab/values.yml"] = []byte(labKeys)
	in := vpntest.New(t)
	for name, value := range map[string]string{"WS_IKEWARD_P12": base64.StdEncoding.EncodeToString(in.P12),
		"WS_IKEWARD_SSWAN": vpntest.Sswan, "WS_IKEWARD_PASSWORD": vpntest.Password} {
		mac.Results[fnoxGet(mac, name)] = effecttest.Result{Out: []byte(value + "\n")}
	}
	mac.Results["profiles list"] = effecttest.Result{Out: []byte("There are no configuration profiles installed\n")}
	mac.Results["scutil --nc list"] = effecttest.Result{Out: []byte(vpnNoService)}
	mac.Results["rm -rf -- "+vpnDir] = effecttest.Result{}
	mac.Results["open "+vpnFile] = effecttest.Result{}
	mac.Results[vpnRemove] = effecttest.Result{}
	mac.After = map[string]map[string]effecttest.Result{
		"open " + vpnFile: {"profiles list": {Out: []byte(vpnShown)}},
		vpnRemove:         {"profiles list": {Out: []byte("There are no configuration profiles installed\n")}},
	}
	return p, mac
}

func TestVPNInstallReadsTheSecretsThenOpensTheProfile(t *testing.T) {
	p, mac := vpnFixture(t)
	status, stdout, stderr := runWs(p, "macos", "vpn", "install")
	if status != 0 {
		t.Fatalf("install: status = %d, stderr = %q", status, stderr)
	}
	at := -1
	for _, part := range []string{" git clone ", "terminal " + fnoxGet(mac, "WS_IKEWARD_P12"),
		"terminal " + fnoxGet(mac, "WS_IKEWARD_PASSWORD"), "mkdir " + vpnDir + " 700", "write " + vpnFile + " 600",
		"run open " + vpnFile, "run profiles list", "run rm -rf -- " + vpnDir, "run rm -rf " + mac.Base} {
		i := callAt(mac.Calls[at+1:], part)
		if i < 0 {
			t.Fatalf("%q does not come after %d in\n%q", part, at, mac.Calls)
		}
		at += i + 1
	}
	if rooted(mac.Calls) || !strings.Contains(stdout, "installed ws.vpn.lab") {
		t.Errorf("calls %q, stdout %q; want no sudo, and the install said", mac.Calls, stdout)
	}
	seen := strings.Join(mac.Calls, "\n") + stdout + stderr
	for _, data := range mac.Machine.Files {
		seen += string(data)
	}
	if strings.Contains(seen, vpntest.Password) {
		t.Error("the .p12's real password reached a call, a file or the output")
	}
}

// Each refusal comes before the Nano's touches.
func TestVPNInstallRefusesBeforeTheSecrets(t *testing.T) {
	for name, set := range map[string]func(enginecli.Env) enginecli.Env{
		"no TMPDIR": func(p enginecli.Env) enginecli.Env { return withEnv(p, map[string]string{"HOME": "/h"}) },
		"root":      func(p enginecli.Env) enginecli.Env { p.Euid = 0; return p },
	} {
		p, mac := vpnFixture(t)
		status, _, stderr := runWs(set(p), "macos", "vpn", "install")
		if status == 0 || callAt(mac.Calls, " git clone ") >= 0 || callAt(mac.Calls, "fnox") >= 0 {
			t.Errorf("%s: status %d, stderr %q, calls %q; want a refusal before the clone", name, status, stderr, mac.Calls)
		}
	}
}

func TestVPNUninstallWithNoProfileAsksNoSudo(t *testing.T) {
	p, mac := vpnFixture(t)
	status, stdout, stderr := runWs(p, "macos", "vpn", "uninstall")
	if status != 0 || rooted(mac.Calls) || !strings.Contains(stdout, "uninstall changes nothing") {
		t.Errorf("status %d, stdout %q, stderr %q, calls %q; want nothing done and no sudo", status, stdout, stderr, mac.Calls)
	}
}

func TestVPNUninstallTakesEachServersProfile(t *testing.T) {
	p, mac := vpnFixture(t)
	const wsShown, wsRemove = "_computerlevel[2] attribute: profileIdentifier: ws.vpn.ws\n",
		"profiles remove -identifier ws.vpn.ws"
	mac.Results["profiles list"] = effecttest.Result{Out: []byte(vpnShown + wsShown)}
	mac.Results[wsRemove] = effecttest.Result{}
	mac.After[vpnRemove] = map[string]effecttest.Result{"profiles list": {Out: []byte(wsShown)}}
	none := effecttest.Result{Out: []byte("There are no configuration profiles installed\n")}
	mac.After[wsRemove] = map[string]effecttest.Result{"profiles list": none}
	status, stdout, stderr := runWs(p, "macos", "vpn", "uninstall")
	for _, name := range []string{"lab", "ws"} {
		if status != 0 || callAt(mac.Calls, "root profiles remove -identifier ws.vpn."+name) < 0 ||
			!strings.Contains(stdout, "took ws.vpn."+name+" off") {
			t.Errorf("status %d, stdout %q, stderr %q, calls %q; want %s's profile removed by sudo", status, stdout,
				stderr, mac.Calls, name)
		}
	}
	if status, _, stderr := runWs(p, "macos", "vpn", "uninstall", "--server", "box"); status == 0 ||
		!strings.Contains(stderr, "box") {
		t.Errorf("--server box: status %d, stderr %q; want an unknown server refused", status, stderr)
	}
}
