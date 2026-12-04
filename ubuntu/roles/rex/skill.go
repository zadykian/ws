// Package rex is the rex role's procedure that no kind holds: Rex's skill and its hook for claude.
// A command of ws runs it for the role's unit. See ubuntu/roles/rex/README.md.
package rex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
)

// setup sets claude alone up, not each agent that Rex finds. Naming is on by the flag: a setup
// without it keeps the choice in place, and a first one leaves naming off.
var setup = []string{"skill", "setup", "--agent", "claude", "--session-naming"}

// Skill has rex skill setup write Rex's skill and its hook for a session's start into claude's
// files. Rex's own dry run is its plan, so that an upgrade of Rex that changes either makes it due.
type Skill struct {
	M    effect.Machine
	User account.User
}

// report is the --json of rex skill setup: a step for the skill and one for the hook.
type report struct {
	Steps []struct {
		Kind   string `json:"kind"`
		Path   string `json:"path"`
		Change string `json:"change"`
	} `json:"steps"`
}

type runSetup struct {
	s   Skill
	due []string
}

func (r runSetup) String() string {
	return "run rex skill setup for claude: " + strings.Join(r.due, ", ")
}

func (r runSetup) Apply(ctx context.Context) error {
	return r.s.User.Pass(ctx, r.s.M, "rex", setup...)
}

// Plan reads the dry run's report, which rex prints where it exits 1 too. A conflict is a skill
// named rex that Rex did not write: ws runs no --force, and a setup would still write the hook.
func (s Skill) Plan(ctx context.Context) ([]resource.Change, error) {
	out, runErr := s.User.Output(ctx, s.M, "rex", slices.Concat(setup, []string{"--dry-run", "--json"})...)
	var r report
	if err := json.Unmarshal(out, &r); err != nil {
		return nil, fmt.Errorf("read rex skill setup's dry run: %w", errors.Join(runErr, err))
	}
	if len(r.Steps) == 0 {
		return nil, errors.Join(runErr, errors.New("rex skill setup's dry run named no item"))
	}
	var due []string
	for _, st := range r.Steps {
		switch st.Change {
		case "unchanged":
		case "conflict":
			return nil, fmt.Errorf("%s is a skill that Rex did not write, which rex skill setup leaves: remove it, "+
				"and the next run writes Rex's", st.Path)
		default:
			due = append(due, st.Kind+" "+st.Change)
		}
	}
	if runErr != nil {
		return nil, fmt.Errorf("rex skill setup's dry run: %w", runErr)
	}
	if len(due) == 0 {
		return nil, nil
	}
	return []resource.Change{runSetup{s, due}}, nil
}
