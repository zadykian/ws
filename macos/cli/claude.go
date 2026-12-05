package cli

import (
	"context"
	"errors"
	"strconv"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/claudecfg"
	"github.com/zadykian/ws/macos/roles/claude"
)

// newClaudeCmd returns ws macos claude, whose settings command claude's unit runs.
func newClaudeCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("claude", "the commands of claude's unit", enginecli.Procedure("settings",
		"add to claude's user settings what they lack of the set "+claude.PermissionSet+" and of the choices",
		"It adds to ~/.claude/settings.json the rules of the permission set "+claude.PermissionSet+" and the choices that "+
			"a guest's claude takes, from the same files, and keeps each value already there. It holds cleanupPeriodDays at "+
			strconv.Itoa(claudecfg.KeepDays)+". It runs as the user, and needs no claude. --check names each key it "+
			"would add by its path, and cleanupPeriodDays with ws's value, never a value of the file's "+
			"(macos/roles/claude/README.md).",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			home := p.Getenv("HOME")
			if home == "" {
				return nil, errors.New("HOME is not set: claude's settings have no place")
			}
			return []resource.Resource{claude.Settings(p.Machine, home)}, nil
		}))
}
