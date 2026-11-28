package ikeward_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/ikeward"
	"github.com/zadykian/ws/macos/roles/tunnel"
)

// uninstallLine is ikeward's uninstall, as the fake keys it.
const uninstallLine = "/usr/local/sbin/ikeward uninstall"

// installed is switchMachine with ikeward's profile installed, and its uninstall passing.
func installed() *effecttest.Machine {
	m := switchMachine("none")
	m.Dirs[ikeward.ConfDir] = 0o755
	m.Results[uninstallLine] = effecttest.Result{}
	return m
}

func TestUninstallTurnsTheVPNOffThenRunsIkewardsUninstall(t *testing.T) {
	m := installed()
	m.Files[tunnel.YieldFile] = []byte("10.20.0.0/16\n")
	if err := switcher(m, nil).Uninstall(context.Background(), "ws macos ikeward uninstall"); err != nil {
		t.Fatal(err)
	}
	inOrder(t, m.Calls, "root "+keepLine, "root rm -f "+tunnel.YieldFile, "root "+offLine, "root "+uninstallLine)
	if _, ok := m.Files[tunnel.YieldFile]; ok {
		t.Error("uninstall kept the yield")
	}
}

func TestUninstallWithNoProfileCallsNoSudo(t *testing.T) {
	m := switchMachine("none")
	var out bytes.Buffer
	if err := switcher(m, &out).Uninstall(context.Background(), "ws macos ikeward uninstall"); err != nil {
		t.Fatal(err)
	}
	for _, c := range m.Calls {
		if strings.HasPrefix(c, "root ") || strings.Contains(c, " root ") {
			t.Errorf("uninstall with nothing installed called sudo: %q", m.Calls)
			break
		}
	}
	if !strings.Contains(out.String(), "changes nothing") {
		t.Errorf("out = %q, want it to say that nothing changes", out.String())
	}
}

// A failed step stops uninstall, and its error names the command that runs it all again.
func TestUninstallStopsAtAFailedStepAndNamesItsCommand(t *testing.T) {
	for _, line := range []string{keepLine, uninstallLine} {
		m := installed()
		m.Results[line] = effecttest.Result{Err: exit(1)}
		err := switcher(m, nil).Uninstall(context.Background(), "ws macos remove lab")
		if err == nil || !strings.Contains(err.Error(), "run ws macos remove lab again") ||
			strings.Contains(err.Error(), "ikeward off again") {
			t.Errorf("%s fails: err = %v, want one that names remove again alone", line, err)
		}
		if line == keepLine {
			taken(t, m.Calls, uninstallLine)
		}
	}
}

// ikeward's uninstall removes /etc/ikeward first: where it then fails at /var/db/ikeward, uninstall
// must still run again.
func TestUninstallRunsWhereTheRecordsAloneStand(t *testing.T) {
	m := switchMachine("none")
	m.Dirs[ikeward.RecordsDir] = 0o700
	m.Results[uninstallLine] = effecttest.Result{}
	if err := switcher(m, nil).Uninstall(context.Background(), "ws macos ikeward uninstall"); err != nil {
		t.Fatal(err)
	}
	inOrder(t, m.Calls, "root "+keepLine, "root "+offLine, "root "+uninstallLine)
}
