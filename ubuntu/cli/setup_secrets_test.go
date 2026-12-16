package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/setup"
)

const hostTaskPlanLine = hostTaskLine + " -- plan --detailed-exitcode"

func ran(m *effecttest.Machine, line string) bool {
	return slices.Contains(m.Calls, "run "+line)
}

// A guest's secrets are its host's: its setup takes no --secrets, and a clone left on it runs no
// task.
func TestGuestSetupRefusesSecretsAsAnUnknownFlag(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := setupProcess(rel)
	status, stderr := runSetup(p, rel, "--secrets")
	if status != 2 || !strings.Contains(stderr, "unknown flag: --secrets") {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
	leftNothing(t, m, false)
}

func TestGuestSetupRunsTheBootstrapWhereAClonesStands(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := setupProcess(rel)
	m.Dirs[cloneDir] = 0o700
	if status, stderr := runSetup(p, rel); status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
	if !ran(m, bootstrapLine) || slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, "run secrets") }) {
		t.Errorf("calls = %q", m.Calls)
	}
}

func TestHostSetupSecretsRunsTheTaskInPlaceOfTheBootstrapAfterTheSteps(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := hostProcess(rel)
	if status, _, stderr := runHostSetup(p, rel, "--secrets"); status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
	if !ran(m, hostTaskLine) || ran(m, hostBootstrapLine) {
		t.Errorf("calls = %q", m.Calls)
	}
	if task, steps := indexOf(m, "run "+hostTaskLine), indexOf(m, "run git -C /opt/ws clean"); task < steps {
		t.Errorf("the task ran at %d, before the tree's checkout at %d", task, steps)
	}
}

func TestHostSetupSecretsStopsWhereTheTaskFails(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := hostProcess(rel)
	m.Results[hostTaskLine] = effecttest.Result{Err: errors.New("secrets: no secrets key")}
	status, _, stderr := runHostSetup(p, rel, "--secrets")
	if status != 1 || !strings.Contains(stderr, "no secrets key") {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
}

func TestHostSetupPlanSecretsPlansThroughTheTask(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		args   []string
		clone  bool
		result effecttest.Result
		status int
	}{
		"the flag":        {[]string{"--plan", "--secrets"}, false, effecttest.Result{}, 0},
		"a clone":         {[]string{"--plan"}, true, effecttest.Result{}, 0},
		"a change":        {[]string{"--plan", "--secrets"}, false, effecttest.Result{Err: miseExit(2)}, 2},
		"a failed task":   {[]string{"--plan", "--secrets"}, false, effecttest.Result{Err: miseExit(1)}, 1},
		"a clone, a plan": {[]string{"--plan"}, true, effecttest.Result{Err: miseExit(2)}, 2},
	} {
		t.Run(name, func(t *testing.T) {
			rel := setupRelease(miseBody)
			p, m := hostProcess(rel)
			standing(m, rel)
			m.Files[setup.MisercPath] = setup.Miserc("host")
			m.Results[hostTaskPlanLine] = tc.result
			if tc.clone {
				m.Dirs[cloneDir] = 0o700
			}
			if status, _, _ := runHostSetup(p, rel, tc.args...); status != tc.status {
				t.Errorf("status = %d, want %d", status, tc.status)
			}
			if !ran(m, hostTaskPlanLine) || ran(m, hostPlanLine) || ran(m, hostTaskLine) {
				t.Errorf("calls = %q", m.Calls)
			}
		})
	}
}

func TestHostSetupPlanLeavesTheTaskOutWhereAStepIsDue(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := hostProcess(rel)
	standing(m, rel)
	m.Files[setup.MisercPath] = setup.Miserc("host")
	m.Results["git -C /opt/ws rev-parse --verify -q HEAD^{commit}"] = effecttest.Result{Out: []byte("old\n")}
	if status, _, stderr := runHostSetup(p, rel, "--plan", "--secrets"); status != 2 || !strings.Contains(stderr, "would check out v1.2.3") {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
	if ran(m, hostTaskPlanLine) || ran(m, hostTaskLine) {
		t.Errorf("the task ran: %q", m.Calls)
	}
}

// lackingInputs is hostProcess on a host where the plain bootstrap never ran: none of the task's
// inputs stand.
func lackingInputs(rel setup.MiseRelease) (enginecli.Env, *effecttest.Machine) {
	p, m := hostProcess(rel)
	for _, input := range taskInputs {
		delete(m.Files, input)
	}
	return p, m
}

func TestSetupSecretsRunsThePlainBootstrapFirstWhereTheTaskLacksItsInputs(t *testing.T) {
	t.Parallel()
	for _, missing := range taskInputs {
		rel := setupRelease(miseBody)
		p, m := hostProcess(rel)
		delete(m.Files, missing)
		if status, _, stderr := runHostSetup(p, rel, "--secrets"); status != 0 {
			t.Fatalf("no %s: status = %d, stderr = %q", missing, status, stderr)
		}
		plain, task := indexOf(m, "run "+hostBootstrapLine), indexOf(m, "run "+hostTaskLine)
		if plain < 0 || task < plain {
			t.Errorf("no %s: the bootstrap ran at %d and the task at %d, want both in that order", missing, plain, task)
		}
	}
}

func TestSetupSecretsStopsWhereThePlainBootstrapFails(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := lackingInputs(rel)
	m.Results[hostBootstrapLine] = effecttest.Result{Err: miseExit(1)}
	if status, _, _ := runHostSetup(p, rel, "--secrets"); status != 1 || ran(m, hostTaskLine) {
		t.Errorf("status = %d, calls = %q; want 1 and no task", status, m.Calls)
	}
}

func TestSetupSecretsGoesStraightToTheTaskWhereItsInputsStand(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := hostProcess(rel)
	if status, _, stderr := runHostSetup(p, rel, "--secrets"); status != 0 || ran(m, hostBootstrapLine) || !ran(m, hostTaskLine) {
		t.Errorf("status = %d, stderr = %q, calls = %q; want the task alone", status, stderr, m.Calls)
	}
}

func TestSetupSecretsPlansThePlainBootstrapAloneWhereInputsAreMissing(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := lackingInputs(rel)
	standing(m, rel)
	m.Files[setup.MisercPath] = setup.Miserc("host")
	m.Results[hostPlanLine] = effecttest.Result{Err: miseExit(2)}
	status, _, stderr := runHostSetup(p, rel, "--plan", "--secrets")
	if status != 2 || !strings.Contains(stderr, "the task secrets follows the plain bootstrap") {
		t.Errorf("status = %d, stderr = %q; want 2 and the task's note", status, stderr)
	}
	if !ran(m, hostPlanLine) || ran(m, hostTaskPlanLine) {
		t.Errorf("calls = %q; want the plain plan alone", m.Calls)
	}
}
