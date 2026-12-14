package vpn

import (
	"errors"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const removeLine = "profiles remove -identifier ws.vpn.lab"

func uninstallMachine(profiles string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results["profiles list"] = effecttest.Result{Out: []byte(profiles)}
	m.Results["scutil --nc list"] = effecttest.Result{Out: []byte(noService)}
	m.Results[removeLine] = effecttest.Result{}
	m.After = map[string]map[string]effecttest.Result{removeLine: {"profiles list": {Out: []byte(noProfile)}}}
	return m
}

func TestUninstallWithNoProfileAsksNoPassword(t *testing.T) {
	// lab2's profile is not lab's.
	m := uninstallMachine(noProfile + "_computerlevel[1] attribute: profileIdentifier: ws.vpn.lab2\n")
	if took, err := Uninstall(t.Context(), m, "lab", "again"); took || err != nil || len(m.Calls) != 2 {
		t.Errorf("took %v, error %v, calls %q; want nothing done by the two reads", took, err, m.Calls)
	}
}

func TestUninstallRemovesTheProfileBySudoAndChecksItGone(t *testing.T) {
	m := uninstallMachine(labShown)
	took, err := Uninstall(t.Context(), m, "lab", "again")
	if !took || err != nil || m.Calls[2] != "root "+removeLine || len(m.Calls) != 5 {
		t.Errorf("took %v, error %v, calls %q; want the removal by sudo, then the reads", took, err, m.Calls)
	}
}

func TestUninstallFailsWhereTheProfileStays(t *testing.T) {
	m := uninstallMachine(labShown)
	m.After = nil
	if _, err := Uninstall(t.Context(), m, "lab", "again"); err == nil || !strings.Contains(err.Error(), "still stands") {
		t.Errorf("error = %v, want the profile named as still there", err)
	}
	m = uninstallMachine(labShown)
	m.Results[removeLine] = effecttest.Result{Err: errors.New("exit status 1")}
	if _, err := Uninstall(t.Context(), m, "lab", "again"); err == nil || !strings.Contains(err.Error(), "run again again") {
		t.Errorf("error = %v, want the command to run again", err)
	}
}

func TestHoldsTakesAServiceByItsQuotedName(t *testing.T) {
	s := Seen{services: `* (Disconnected)   0A1B   IPSec   "ws lab2"   [IPSec]`}
	if s.Holds("lab") || !s.Holds("lab2") {
		t.Errorf("Holds lab %v and lab2 %v, want lab2 alone", s.Holds("lab"), s.Holds("lab2"))
	}
}
