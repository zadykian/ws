package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const (
	vpnStatus  = "scutil --nc status ws VPN"
	vpnStop    = "scutil --nc stop ws VPN"
	vpnService = `* (Disconnected)   0A1B   IPSec   "ws VPN"   [IPSec]` + "\n"
)

func TestVPNStatusWithNoProfileExitsOffAndAsksNoSudo(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	p, mac := vpnFixture(t)
	mac.Results["scutil --nc list"] = effecttest.Result{Out: []byte(vpnNoService + vpnService)}
	mac.Results[vpnStatus] = effecttest.Result{Out: []byte("Connected\n")}
	status, stdout, stderr := runWs(p, "macos", "vpn", "status")
	if status != 0 || !strings.Contains(stdout, `the VPN "ws VPN": on`) || rooted(mac.Calls) {
		t.Errorf("status %d, stdout %q, stderr %q, calls %q; want the VPN on", status, stdout, stderr, mac.Calls)
	}
	mac.Results[vpnStatus] = effecttest.Result{Out: []byte("Disconnected\n")}
	if status, stdout, _ := runWs(p, "macos", "vpn", "status"); status != 5 || !strings.Contains(stdout, ": off") {
		t.Errorf("status %d, stdout %q; want 5 and the VPN off", status, stdout)
	}
}

func TestVPNOffStopsTheServiceThatStands(t *testing.T) {
	t.Parallel()
	p, mac := vpnFixture(t)
	mac.Results["scutil --nc list"] = effecttest.Result{Out: []byte(vpnNoService + vpnService)}
	mac.Results[vpnStatus] = effecttest.Result{Out: []byte("Connected\n")}
	mac.Results[vpnStop] = effecttest.Result{}
	mac.After[vpnStop] = map[string]effecttest.Result{vpnStatus: {Out: []byte("Disconnected\n")}}
	status, stdout, stderr := runWs(p, "macos", "vpn", "off")
	if status != 0 || callAt(mac.Calls, "run "+vpnStop) < 0 || rooted(mac.Calls) || !strings.Contains(stdout, "is off") {
		t.Errorf("status %d, stdout %q, stderr %q, calls %q; want the VPN stopped", status, stdout, stderr, mac.Calls)
	}
}
