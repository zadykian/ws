package cli

import (
	"context"
	"errors"
	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/macos/roles/claude"
)

func newClaudeCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("claude", "the commands of claude's units", enginecli.Procedure("settings",
		"add to claude's user settings the rules they lack of the set "+claude.PermissionSet,
		"It keeps each value already in ~/.claude/settings.json, and needs no claude. --check names each key it "+
			"would add, never a value of the file's.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			home, err := claudeHome(p)
			if err != nil {
				return nil, err
			}
			return []resource.Resource{claude.Settings(p.Machine, home)}, nil
		}),
		enginecli.Procedure("plugins", "install and enable the toolkit's plugins that claude lacks",
			"It installs at user scope, and does nothing where claude is missing.",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				home, err := claudeHome(p)
				if err != nil {
					return nil, err
				}
				return []resource.Resource{claude.Plugins(p.Machine, home)}, nil
			}))
}

func claudeHome(p enginecli.Env) (string, error) {
	home := p.Getenv("HOME")
	if home == "" {
		return "", errors.New("HOME is not set")
	}
	return home, nil
}
