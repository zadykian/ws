package cli

import (
	"slices"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The two runs of mise that ws macos upgrade makes, as the user, in the order it makes them.
const (
	upgradeFormulae = "run /usr/local/bin/mise -C /opt/ws/macos -E ws,apps bootstrap packages upgrade --manager brew --yes"
	upgradeCasks    = "run /usr/local/bin/mise -C /opt/ws/macos -E ws,apps bootstrap packages upgrade --manager brew-cask --yes"
)

// upgradeFixture is a Mac whose two upgrades end with formulae's and casks' results.
func upgradeFixture(formulae, casks error) (enginecli.Env, *effecttest.Machine) {
	m := effecttest.NewMachine()
	m.Results[strings.TrimPrefix(upgradeFormulae, "run ")] = effecttest.Result{Err: formulae}
	m.Results[strings.TrimPrefix(upgradeCasks, "run ")] = effecttest.Result{Err: casks}
	p := fakeProcess()
	p.Machine = m
	return p, m
}

func runUpgrade(p enginecli.Env, args ...string) (status int, stderr string) {
	status, _, stderr = runWs(p, append([]string{"macos", "upgrade"}, args...)...)
	return status, stderr
}

// runs returns the upgrades that the machine saw, in order.
func runs(m *effecttest.Machine) []string {
	var got []string
	for _, c := range m.Calls {
		if c == upgradeFormulae || c == upgradeCasks {
			got = append(got, c)
		}
	}
	return got
}

func TestUpgradeRunsTheFormulaeThenTheCasks(t *testing.T) {
	t.Parallel()
	p, m := upgradeFixture(nil, nil)
	if status, stderr := runUpgrade(p); status != 0 || stderr != "" {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
	if got, want := runs(m), []string{upgradeFormulae, upgradeCasks}; !slices.Equal(got, want) {
		t.Errorf("runs = %q, want %q", got, want)
	}
}

func TestUpgradeRunsTheCasksWhereTheFormulaeFail(t *testing.T) {
	t.Parallel()
	p, m := upgradeFixture(exitError(1), exitError(1))
	status, stderr := runUpgrade(p)
	if status != 1 || !strings.Contains(stderr, "mise's upgrade of brew failed: exit status 1") ||
		strings.Contains(stderr, "brew-cask") {
		t.Errorf("status = %d, stderr = %q, want 1 and the formulae's error alone", status, stderr)
	}
	if got, want := runs(m), []string{upgradeFormulae, upgradeCasks}; !slices.Equal(got, want) {
		t.Errorf("runs = %q, want %q", got, want)
	}
}

func TestUpgradeFailsWhereTheCasksFail(t *testing.T) {
	t.Parallel()
	p, _ := upgradeFixture(nil, exitError(1))
	if status, stderr := runUpgrade(p); status != 1 || !strings.Contains(stderr, "mise's upgrade of brew-cask failed") {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
}

func TestUpgradeRefusesRootAndAServer(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		root bool
		args []string
		want string
	}{
		{true, nil, "ws macos upgrade: run it as yourself, not root"},
		{false, []string{"--server", "srv"}, "upgrade takes no --server"},
	} {
		p, m := upgradeFixture(nil, nil)
		if c.root {
			p.Euid = 0
		}
		if status, stderr := runUpgrade(p, c.args...); status != 1 || !strings.Contains(stderr, c.want) {
			t.Errorf("status = %d, stderr = %q, want %q", status, stderr, c.want)
		}
		if got := runs(m); len(got) != 0 {
			t.Errorf("runs = %q, want none", got)
		}
	}
}
