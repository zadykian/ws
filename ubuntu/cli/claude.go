package cli

import (
	"context"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/claudecfg"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/claude"
	"github.com/zadykian/ws/ubuntu/values"
)

// claudeReadme is the page that each of claude's commands points to.
const claudeReadme = "ubuntu/roles/claude/README.md"

// newClaudeCmd returns ws ubuntu guest claude: the procedures that the claude role's units run.
func newClaudeCmd(p enginecli.Env, u effect.Units) *cobra.Command {
	return enginecli.Group("claude", "the claude role's procedures, which its units run",
		claudeProcedure(p, u, "settings", "add to claude's user settings the rules they lack of the role's set",
			"It adds the rules of the permission set "+claude.PermissionSet+" and keeps each value already there. "+
				"mise's merge holds the days and the caps on agents, and adds the choices. --check names each key it would "+
				"add by its path, as permissions.allow, and writes nothing ("+claudeReadme+"#user-settings).", claude.SettingsParts),
		claudeProcedure(p, u, "telemetry", "set claude's telemetry keys in the env of its user settings",
			"It sets the keys of WS_CLAUDE_TELEMETRY_ENV and removes those that would send elsewhere, and names "+
				"each key, never its value ("+claudeReadme+"#telemetry).", claude.TelemetryParts),
		claudeCommand(p, u, "history", "drop the entries of claude's prompt history older than its transcripts",
			"It drops each line of ~/.claude/history.jsonl whose timestamp is older than "+strconv.Itoa(claudecfg.KeepDays)+
				" days, and writes the file only where it drops one. Its daily timer runs it as root ("+claudeReadme+
				"#what-claude-keeps).", claude.HistoryParts),
		claudeProcedure(p, u, "share", "link claude's transcripts and login into the volume of the guest's tree",
			"It links ~/.claude/projects and ~/.claude/.credentials.json into the volume at "+handles.ClaudeDir+
				", which the guest and each fork of it mount. It refuses a projects directory that holds files ("+
				claudeReadme+"#shared-with-the-forks).", claude.SharedParts),
		claudeRecord(p),
		claudeSession(p),
		claudeProcedure(p, u, "plugins", "install the toolkit's plugins and add the marketplaces that claude lacks",
			"It adds the toolkit's marketplace where claude lists none of its name, and installs at user scope each "+
				"plugin that claude does not list as enabled there. It then adds each marketplace of WS_CLAUDE_MARKETPLACES "+
				"that claude lacks. --check names each change, and adds and installs nothing ("+claudeReadme+"#the-toolkit).",
			claude.PluginsParts))
}

// claudeRecord returns the command that claude's SessionStart hook runs. It prints nothing on
// stdout, which claude would pass to the model, and exits 0 on a fault, which only its stderr tells.
func claudeRecord(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "record",
		Short: "record the conversation that a fork's claude opens, from the SessionStart hook's input",
		Long: "It reads the SessionStart hook's JSON on standard input and, in a fork, writes the conversation's id for the " +
			"directory that claude started in, CLAUDE_PROJECT_DIR, else the input's cwd, to the fork's own record, which " +
			"`claude session` reads. Outside a fork it writes nothing. " +
			"It prints a fault on standard error and exits 0, so that no hook breaks a session (" + claudeReadme +
			"#sessions-in-a-fork).",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := claude.Record(p.Machine, c.InOrStdin(), p.Getenv("CLAUDE_PROJECT_DIR")); err != nil {
				_, _ = fmt.Fprintln(c.ErrOrStderr(), "claude record:", err)
			}
			return nil
		},
	}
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
