package rex_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/rex"
)

// The setup and its dry run, as root runs them with no session of its own.
const (
	setup  = "env -i -C /root HOME=/root " + systemPath + " rex skill setup --agent claude --session-naming"
	dryRun = setup + " --dry-run --json"
)

// report is rex skill setup's --json, with the change of the skill and of the hook.
func report(skill, hook string) []byte {
	return []byte(`{"dry_run":true,"action":"install","scope":"user","steps":[` +
		`{"harnesses":["claude"],"kind":"skill","path":"/root/.claude/skills/rex","change":"` + skill + `"},` +
		`{"harnesses":["claude"],"kind":"hook","path":"/root/.claude/settings.json","change":"` + hook + `"}]}` + "\n")
}

// skillPlan plans the skill for root on a machine whose dry run answers dry.
func skillPlan(t *testing.T, dry effecttest.Result) (*effecttest.Machine, rex.Skill, []string, error) {
	m := effecttest.NewMachine()
	m.Results[dryRun] = dry
	s := rex.Skill{M: m, User: account.User{Name: "root", Home: "/root"}}
	changes, err := s.Plan(t.Context())
	var got []string
	for _, c := range changes {
		got = append(got, step.Headline(c))
	}
	return m, s, got, err
}

// The setup is due where its dry run names a change of either item, as after an upgrade of Rex,
// and the plan names each. Where both are unchanged, nothing is due.
func TestTheSkillIsDueWhereTheDryRunNamesAChange(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		skill, hook string
		want        []string
	}{
		{"unchanged", "unchanged", nil},
		{"created", "created", []string{"run rex skill setup for claude: skill created, hook created"}},
		{"unchanged", "updated", []string{"run rex skill setup for claude: hook updated"}},
		{"updated", "unchanged", []string{"run rex skill setup for claude: skill updated"}},
	} {
		_, _, got, err := skillPlan(t, effecttest.Result{Out: report(tc.skill, tc.hook)})
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s, %s: plan = %q, %v; want %q", tc.skill, tc.hook, got, err, tc.want)
		}
	}
}

// The change runs the setup itself, after which the dry run finds nothing.
func TestTheSkillsChangeRunsTheSetup(t *testing.T) {
	t.Parallel()
	m, s, _, _ := skillPlan(t, effecttest.Result{Out: report("created", "created")})
	m.Results[setup] = effecttest.Result{}
	m.After = map[string]map[string]effecttest.Result{setup: {dryRun: {Out: report("unchanged", "unchanged")}}}
	changes, err := s.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("plan = %v, %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.Calls, "run "+setup) {
		t.Errorf("calls %q, want the setup", m.Calls)
	}
	if changes, err = s.Plan(t.Context()); err != nil || len(changes) != 0 {
		t.Errorf("second plan = %v, %v", changes, err)
	}
}

// A skill named rex that Rex did not write fails the plan, by its path. ws runs no setup: it passes
// no --force, and a setup would still write the hook. rex's dry run exits 1 there.
func TestAForeignSkillFailsThePlan(t *testing.T) {
	t.Parallel()
	m, _, got, err := skillPlan(t, effecttest.Result{Out: report("conflict", "created"), Err: os.ErrInvalid})
	if err == nil || !strings.Contains(err.Error(), "/root/.claude/skills/rex") || got != nil {
		t.Errorf("plan = %q, %v; want the skill's path in an error", got, err)
	}
	for _, c := range m.Calls {
		if strings.HasSuffix(c, "--session-naming") {
			t.Errorf("ran the setup: %q", c)
		}
	}
}

// A dry run that fails without a report, or reports no item, fails the plan: neither says that a
// setup would change nothing.
func TestADryRunWithNoReportFailsThePlan(t *testing.T) {
	t.Parallel()
	for name, dry := range map[string]effecttest.Result{
		"no rex":   {Err: os.ErrNotExist},
		"no steps": {Out: []byte(`{"dry_run":true,"steps":[]}`)},
		"no JSON":  {Out: []byte("Dry run: nothing was changed.\n")},
	} {
		if _, _, got, err := skillPlan(t, dry); err == nil {
			t.Errorf("%s: plan = %q, want an error", name, got)
		}
	}
}
