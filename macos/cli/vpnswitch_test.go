package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const (
	vpnStatus  = "scutil --nc status ws lab"
	vpnStop    = "scutil --nc stop ws lab"
	vpnService = `* (Disconnected)   0A1B   IPSec   "ws lab"   [IPSec]` + "\n"
)

func TestVPNStatusWithNoProfileExitsOffAndAsksNoSudo(t *testing.T) {
	p, mac := vpnFixture(t)
	status, stdout, stderr := runWs(p, "macos", "vpn", "status")
	if status != 5 || rooted(mac.Calls) || !strings.Contains(stdout, "no VPN profile of ws stands") ||
		callAt(mac.Calls, "scutil --nc status") >= 0 {
		t.Errorf("status %d, stdout %q, stderr %q, calls %q; want 5 and none named", status, stdout, stderr, mac.Calls)
	}
	for verb, want := range map[string]int{"on": 1, "off": 0} {
		if status, stdout, stderr := runWs(p, "macos", "vpn", verb); status != want ||
			!strings.Contains(stdout+stderr, "no VPN profile of ws stands") {
			t.Errorf("%s: status %d, stdout %q, stderr %q; want %d and none named", verb, status, stdout, stderr, want)
		}
	}
}

func TestVPNStatusReadsTheServiceOfTheProfileThatStands(t *testing.T) {
	p, mac := vpnFixture(t)
	mac.Results["scutil --nc list"] = effecttest.Result{Out: []byte(vpnNoService + vpnService)}
	mac.Results[vpnStatus] = effecttest.Result{Out: []byte("Connected\n")}
	status, stdout, stderr := runWs(p, "macos", "vpn", "status")
	if status != 0 || !strings.Contains(stdout, `the VPN "ws lab": on`) || rooted(mac.Calls) {
		t.Errorf("status %d, stdout %q, stderr %q, calls %q; want lab's VPN on", status, stdout, stderr, mac.Calls)
	}
	mac.Results[vpnStatus] = effecttest.Result{Out: []byte("Disconnected\n")}
	if status, stdout, _ := runWs(p, "macos", "vpn", "status"); status != 5 || !strings.Contains(stdout, ": off") {
		t.Errorf("status %d, stdout %q; want 5 and lab's VPN off", status, stdout)
	}
}

func TestVPNOffStopsTheServiceThatStands(t *testing.T) {
	p, mac := vpnFixture(t)
	mac.Results["scutil --nc list"] = effecttest.Result{Out: []byte(vpnNoService + vpnService)}
	mac.Results[vpnStatus] = effecttest.Result{Out: []byte("Connected\n")}
	mac.Results[vpnStop] = effecttest.Result{}
	mac.After[vpnStop] = map[string]effecttest.Result{vpnStatus: {Out: []byte("Disconnected\n")}}
	status, stdout, stderr := runWs(p, "macos", "vpn", "off")
	if status != 0 || callAt(mac.Calls, "run "+vpnStop) < 0 || rooted(mac.Calls) || !strings.Contains(stdout, "is off") {
		t.Errorf("status %d, stdout %q, stderr %q, calls %q; want lab's VPN stopped", status, stdout, stderr, mac.Calls)
	}
}

func TestVPNSwitchRefusesTwoProfilesWithNoServer(t *testing.T) {
	p, mac := vpnFixture(t)
	mac.Results["profiles list"] = effecttest.Result{Out: []byte(vpnShown +
		"_computerlevel[2] attribute: profileIdentifier: ws.vpn.ws\n")}
	status, _, stderr := runWs(p, "macos", "vpn", "status")
	if status != 1 || !strings.Contains(stderr, "name one by --server") {
		t.Errorf("status %d, stderr %q; want both refused", status, stderr)
	}
	mac.Results[vpnStatus] = effecttest.Result{Out: []byte("Disconnected\n")}
	if status, stdout, stderr := runWs(p, "macos", "vpn", "status", "--server", "lab"); status != 5 ||
		!strings.Contains(stdout, `"ws lab": off`) {
		t.Errorf("--server lab: status %d, stdout %q, stderr %q; want lab's VPN off", status, stdout, stderr)
	}
}
