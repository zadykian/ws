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

// newClaudeCmd returns ws macos claude, whose commands claude's units run.
func newClaudeCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("claude", "the commands of claude's units", enginecli.Procedure("settings",
		"add to claude's user settings what they lack of the set "+claude.PermissionSet+" and of the choices",
		"It adds to ~/.claude/settings.json the rules of the permission set "+claude.PermissionSet+" and the choices that "+
			"a guest's claude takes, from the same files, and keeps each value already there. It holds cleanupPeriodDays at "+
			strconv.Itoa(claudecfg.KeepDays)+", and claude's two caps on agents in env at the Mac's logical cores. It runs as "+
			"the user, and needs no claude. --check names each key it would add by its path, and each held key that "+
			"differs with ws's value, never a value of the file's (macos/roles/claude/README.md).",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			home, err := claudeHome(p)
			if err != nil {
				return nil, err
			}
			return []resource.Resource{claude.Settings(p.Machine, home)}, nil
		}),
		enginecli.Procedure("plugins", "install and enable the toolkit's plugins that claude lacks",
			"It adds the toolkit's marketplace where claude lists none of its name, and installs at user scope each plugin "+
				"that claude does not list as enabled there, as a guest's role does. It runs as the user, by "+claude.Bin+
				", and does nothing where claude is missing. --check names each change and installs nothing "+
				"(macos/roles/claude/README.md).",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				home, err := claudeHome(p)
				if err != nil {
					return nil, err
				}
				return []resource.Resource{claude.Plugins(p.Machine, home)}, nil
			}))
}

// claudeHome is the user's home, which holds claude's settings.
func claudeHome(p enginecli.Env) (string, error) {
	home := p.Getenv("HOME")
	if home == "" {
		return "", errors.New("HOME is not set: claude's settings have no place")
	}
	return home, nil
}
