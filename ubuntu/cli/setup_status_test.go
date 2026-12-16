package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// mise's plan leaves a [dotfiles] merge out, so a guest's plan with nothing to do asks the status,
// whose difference exits 2, as the Mac's does.
func TestSetupPlanAsksMisesStatusAfterAPlanWithNothingToDo(t *testing.T) {
	t.Parallel()
	report := `{"dotfiles": {"edits": [{"state": "differs"}]}}`
	for name, tc := range map[string]struct {
		result effecttest.Result
		status int
		table  bool
	}{
		"in sync":       {effecttest.Result{Out: []byte("{}")}, 0, false},
		"a difference":  {effecttest.Result{Out: []byte(report), Err: miseExit(1)}, 2, true},
		"an error":      {effecttest.Result{Err: miseExit(1)}, 1, false},
		"text, no JSON": {effecttest.Result{Out: []byte("Error: no config"), Err: miseExit(1)}, 1, false},
	} {
		t.Run(name, func(t *testing.T) {
			rel := setupRelease(miseBody)
			p, m := setupProcess(rel)
			standing(m, rel)
			m.Results[planLine] = effecttest.Result{}
			m.Results[statusLine] = tc.result
			m.Results[statusTableLine] = effecttest.Result{Err: miseExit(1)}
			status, stderr := runSetup(p, rel, "--plan")
			if status != tc.status {
				t.Errorf("status = %d, want %d, stderr = %q", status, tc.status, stderr)
			}
			if shown := slices.Contains(m.Calls, "run "+statusTableLine); shown != tc.table {
				t.Errorf("the table of what differs was shown = %v, want %v", shown, tc.table)
			}
			if slices.Contains(m.Calls, "run "+bootstrapLine) {
				t.Errorf("the plan ran the bootstrap: %q", m.Calls)
			}
		})
	}
}

func TestSetupPlanAsksNoStatusWhereThePlanHasAChange(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := setupProcess(rel)
	standing(m, rel)
	m.Results[planLine] = effecttest.Result{Err: miseExit(2)}
	if status, _ := runSetup(p, rel, "--plan"); status != 2 {
		t.Errorf("status = %d, want 2", status)
	}
	if indexOf(m, "run "+bootstrapLine+" status") >= 0 {
		t.Errorf("the status ran: %q", m.Calls)
	}
}

// TestOnlyASideThatAsksTheStatusHoldsDotfiles keeps a [dotfiles] entry out of a side whose plan
// asks mise's plan alone, which leaves the entry out: that plan would pass a file that differs.
func TestOnlyASideThatAsksTheStatusHoldsDotfiles(t *testing.T) {
	t.Parallel()
	sides := map[string]setupSide{"mise.guest.toml": guestSetup, "mise.host.toml": hostSetup, "mise.secrets.toml": hostSetup}
	for _, role := range roleDirs(t) {
		for name, side := range sides {
			text, err := os.ReadFile(filepath.Join(rolesDir, role, name)) //nolint:gosec // a file of the roles, named above
			if errors.Is(err, fs.ErrNotExist) {
				continue
			} else if err != nil {
				t.Fatal(err)
			}
			var c struct {
				Dotfiles map[string]any `toml:"dotfiles"`
			}
			if err := toml.Unmarshal(text, &c); err != nil {
				t.Fatalf("%s/%s: %v", role, name, err)
			}
			if len(c.Dotfiles) > 0 && !side.dotfiles {
				t.Errorf("%s/%s holds [dotfiles], which the %s's plan does not see", role, name, side.name)
			}
		}
	}
}
