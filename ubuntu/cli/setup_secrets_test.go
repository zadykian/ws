package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"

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
	rel := setupRelease(miseBody)
	p, m := setupProcess(rel)
	status, stderr := runSetup(p, rel, "--secrets")
	if status != 2 || !strings.Contains(stderr, "unknown flag: --secrets") {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
	leftNothing(t, m, false)
}

func TestGuestSetupRunsTheBootstrapWhereAClonesStands(t *testing.T) {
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
	rel := setupRelease(miseBody)
	p, m := hostProcess(rel)
	m.Results[hostTaskLine] = effecttest.Result{Err: errors.New("secrets: no secrets key")}
	status, _, stderr := runHostSetup(p, rel, "--secrets")
	if status != 1 || !strings.Contains(stderr, "no secrets key") {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
}

func TestHostSetupPlanSecretsPlansThroughTheTask(t *testing.T) {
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
