package cli

import (
	"context"
	"strconv"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/claudecfg"
	"github.com/zadykian/ws/ubuntu/roles/claude"
	"github.com/zadykian/ws/ubuntu/values"
)

// claudeReadme is the page that each of claude's commands points to.
const claudeReadme = "ubuntu/roles/claude/README.md"

// newClaudeCmd returns ws ubuntu guest claude: the procedures that the claude role's units run.
func newClaudeCmd(p enginecli.Env, u effect.Units) *cobra.Command {
	return enginecli.Group("claude", "the claude role's procedures, which its units run",
		claudeProcedure(p, u, "settings", "add to claude's user settings what they lack of the role's",
			"It adds the rules of the permission set "+claude.PermissionSet+", and the role's choices, "+
				"and keeps each value already there. It holds cleanupPeriodDays at "+strconv.Itoa(claudecfg.KeepDays)+", so that claude "+
				"keeps a session's transcript that long ("+claudeReadme+"#what-claude-keeps). It holds claude's two caps on agents "+
				"in env at the guest's cores, as nproc counts them. --check names each key it would add by its path, as worktree.baseRef, "+
				"and each held key that differs with ws's value, and writes nothing ("+claudeReadme+"#user-settings).", claude.SettingsParts),
		claudeProcedure(p, u, "telemetry", "set claude's telemetry keys in the env of its user settings",
			"It sets the keys of WS_CLAUDE_TELEMETRY_ENV and removes those that would send elsewhere, and names "+
				"each key, never its value ("+claudeReadme+"#telemetry).", claude.TelemetryParts),
		claudeCommand(p, u, "history", "drop the entries of claude's prompt history older than its transcripts",
			"It drops each line of ~/.claude/history.jsonl whose timestamp is older than "+strconv.Itoa(claudecfg.KeepDays)+
				" days, and writes the file only where it drops one. Its daily timer runs it as root ("+claudeReadme+
				"#what-claude-keeps).", claude.HistoryParts),
		claudeProcedure(p, u, "marketplaces", "add the plugin marketplaces of WS_CLAUDE_MARKETPLACES that claude lacks",
			"An empty list asks claude nothing ("+claudeReadme+"#plugin-marketplaces).", claude.MarketplacesParts),
		claudeProcedure(p, u, "plugins", "install and enable the toolkit's plugins that claude lacks",
			"It adds the toolkit's marketplace where claude lists none of its name, and installs at user scope each "+
				"plugin that claude does not list as enabled there. --check names each change and installs nothing ("+
				claudeReadme+"#the-toolkit).", claude.PluginsParts))
}

// claudeProcedure returns a command of claude's that the role's run state runs, as root and after
// the one before.
func claudeProcedure(p enginecli.Env, u effect.Units, use, short, long string, proc claude.Procedure) *cobra.Command {
	return claudeCommand(p, u, use, short, long+" The claude role's run state runs it as root.", proc)
}

// claudeCommand returns a command of claude's that settles the parts of proc, for root and the
// values of /etc/ws/values.yml.
func claudeCommand(p enginecli.Env, u effect.Units, use, short, long string, proc claude.Procedure) *cobra.Command {
	return procedure(use, short, long, func(ctx context.Context, out effect.Out) ([]resource.Resource, error) {
		v, err := values.Load(p.Machine, guestVars)
		if err != nil {
			return nil, err
		}
		a, err := rootUser.Lookup(ctx, p.Machine)
		if err != nil {
			return nil, err
		}
		return proc(v, a, p.Machine, u, out), nil
	})
}
