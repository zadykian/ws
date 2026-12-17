package vpn

import (
	"errors"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const removeLine = "profiles remove -identifier ws.vpn"

func uninstallMachine(profiles string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results["profiles list"] = effecttest.Result{Out: []byte(profiles)}
	m.Results["scutil --nc list"] = effecttest.Result{Out: []byte(noService)}
	m.Results[removeLine] = effecttest.Result{}
	m.After = map[string]map[string]effecttest.Result{removeLine: {"profiles list": {Out: []byte(noProfile)}}}
	return m
}

func TestUninstallWithNoProfileAsksNoPassword(t *testing.T) {
	t.Parallel()
	// Another profile whose identifier starts alike is not ws's.
	m := uninstallMachine(noProfile + "_computerlevel[1] attribute: profileIdentifier: ws.vpn.lab\n")
	if took, err := Uninstall(t.Context(), m); took || err != nil || len(m.Calls) != 2 {
		t.Errorf("took %v, error %v, calls %q; want nothing done by the two reads", took, err, m.Calls)
	}
}

func TestUninstallRemovesTheProfileBySudoAndChecksItGone(t *testing.T) {
	t.Parallel()
	m := uninstallMachine(shown)
	took, err := Uninstall(t.Context(), m)
	if !took || err != nil || m.Calls[2] != "root "+removeLine || len(m.Calls) != 5 {
		t.Errorf("took %v, error %v, calls %q; want the removal by sudo, then the reads", took, err, m.Calls)
	}
}

func TestUninstallFailsWhereTheProfileStays(t *testing.T) {
	t.Parallel()
	m := uninstallMachine(shown)
	m.After = nil
	if _, err := Uninstall(t.Context(), m); err == nil || !strings.Contains(err.Error(), "still stands") {
		t.Errorf("error = %v, want the profile named as still there", err)
	}
	m = uninstallMachine(shown)
	m.Results[removeLine] = effecttest.Result{Err: errors.New("exit status 1")}
	if _, err := Uninstall(t.Context(), m); err == nil || !strings.Contains(err.Error(), "run ws macos vpn uninstall again") {
		t.Errorf("error = %v, want the command to run again", err)
	}
}

func TestHoldsTakesAServiceByItsQuotedName(t *testing.T) {
	t.Parallel()
	for services, want := range map[string]bool{
		`* (Disconnected)   0A1B   IPSec   "ws VPN"   [IPSec]`:     true,
		`* (Disconnected)   0A1B   IPSec   "ws VPN 2"   [IPSec]`:   false,
		`* (Disconnected)   0A1B   IPSec   "the ws VPN"   [IPSec]`: false,
	} {
		if got := (Seen{services: services}).Holds(); got != want {
			t.Errorf("Holds of %q = %v, want %v", services, got, want)
		}
	}
}
