package resource

import (
	"context"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
)

// Command runs a program as ws's own user, as a change that applies itself.
type Command struct {
	M    effect.Machine
	Name string
	Args []string
}

// String names the command alone, as --check prints it before a run and a run prints it after.
func (c Command) String() string { return strings.Join(append([]string{c.Name}, c.Args...), " ") }

// Apply runs the command.
func (c Command) Apply(ctx context.Context) error { return c.M.Pass(ctx, false, c.Name, c.Args...) }
