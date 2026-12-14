package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

// fnoxGet is the line of fnox get of the shared value name, in mac's clone.
func fnoxGet(mac *secretstest.Mac, name string) string {
	return "env -u FNOX_AGE_KEY -u FNOX_PROFILE PATH=/usr/local/bin FNOX_AGE_KEY_FILE=" + fnoxKeyFile +
		` sh -c cd "$1" && shift && exec "$@" sh ` + mac.Dir + " fnox get " + name
}

func rooted(calls []string) bool {
	return slices.ContainsFunc(calls, func(c string) bool { return strings.HasPrefix(c, "root ") })
}

// Each failure stops before the profile is opened, and names what to do.
func TestVPNInstallRefusesAndSaysWhatToDo(t *testing.T) {
	for name, tt := range map[string]struct {
		set   func(*secretstest.Mac)
		reads string
	}{
		"no fnox key file": {func(mac *secretstest.Mac) { delete(mac.Machine.Files, fnoxKeyFile) },
			"run ws macos secrets init"},
		"an empty input": {func(mac *secretstest.Mac) {
			mac.Results[fnoxGet(mac, "WS_VPN_SSWAN")] = effecttest.Result{Out: []byte("\n")}
		}, "fnox set WS_VPN_SSWAN --provider age"},
		"a missing input": {func(mac *secretstest.Mac) {
			mac.Results[fnoxGet(mac, "WS_VPN_PASSWORD")] = effecttest.Result{Err: errors.New("exit status 1")}
		}, "run ws macos secrets init"},
		"a .p12 of no base64": {func(mac *secretstest.Mac) {
			mac.Results[fnoxGet(mac, "WS_VPN_P12")] = effecttest.Result{Out: []byte("not base64!\n")}
		}, "set it again by fnox set WS_VPN_P12 --provider age"},
		"a loopback resolver": {func(mac *secretstest.Mac) {
			mac.Results[fnoxGet(mac, "WS_VPN_DNS")] = effecttest.Result{Out: []byte("127.0.0.53\n")}
		}, "WS_VPN_DNS is no global unicast IPv4 address"},
		"a domain in capitals": {func(mac *secretstest.Mac) {
			mac.Results[fnoxGet(mac, "WS_VPN_DOMAINS")] = effecttest.Result{Out: []byte("Corp.test\n")}
		}, "WS_VPN_DOMAINS holds no domains"},
	} {
		p, mac := vpnFixture(t)
		tt.set(mac)
		status, _, stderr := runWs(p, "macos", "vpn", "install")
		if status == 0 || !strings.Contains(stderr, tt.reads) || callAt(mac.Calls, "open ") >= 0 || rooted(mac.Calls) {
			t.Errorf("%s: status %d, stderr %q, calls %q; want a refusal naming %q before the open", name, status,
				stderr, mac.Calls, tt.reads)
		}
	}
}

// Each fnox get is a process of its own, so the Nano asks its PIN for each: the help says so.
func TestVPNInstallHelpSaysEachReadAsksThePIN(t *testing.T) {
	long := newVPNInstallCmd(enginecli.Env{}).Long
	if strings.Contains(long, "PIN once") || !strings.Contains(long, "asks its PIN and a touch for each") {
		t.Errorf("the help says %q, want the PIN asked for each read", long)
	}
}
