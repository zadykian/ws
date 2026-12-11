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
	"github.com/zadykian/ws/ubuntu/roles/claude"
	"github.com/zadykian/ws/ubuntu/values"
)

func newClaudeCmd(p enginecli.Env, u effect.Units) *cobra.Command {
	return enginecli.Group("claude", "the claude role's procedures, which its units run",
		claudeCommand(p, u, "settings", "add to claude's user settings the rules they lack of the role's set",
			"It adds the rules of the permission set "+claude.PermissionSet+", and keeps each value already there. "+
				"--check names each key it would add by its path, as permissions.allow, never its value.", claude.SettingsParts),
		claudeCommand(p, u, "telemetry", "set claude's telemetry keys in the env of its user settings",
			"It sets the keys of WS_CLAUDE_TELEMETRY_ENV, removes those that would send elsewhere, and names "+
				"each key, never its value.", claude.TelemetryParts),
		claudeCommand(p, u, "history", "drop the entries of claude's prompt history older than its transcripts",
			"It drops each line of ~/.claude/history.jsonl older than "+strconv.Itoa(claudecfg.KeepDays)+
				" days, and writes the file only where it drops one.", claude.HistoryParts),
		claudeCommand(p, u, "share", "link claude's transcripts and login into the volume of the guest's tree",
			"It links ~/.claude/projects and ~/.claude/.credentials.json into the volume that the guest and each "+
				"of its forks mount. It refuses a projects directory that holds files.", claude.SharedParts),
		claudeRecord(p),
		claudeSession(p),
		claudeCommand(p, u, "plugins", "install the toolkit's plugins and add the marketplaces that claude lacks",
			"It installs at user scope, and adds each marketplace of WS_CLAUDE_MARKETPLACES that claude lacks.",
			claude.PluginsParts))
}

// claudeRecord returns the command that claude's SessionStart hook runs. It prints nothing on
// stdout, which claude would pass to the model, and exits 0 on a fault, which only its stderr
// tells.
func claudeRecord(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "record",
		Short: "record the conversation that a fork's claude opens, from the SessionStart hook's input",
		Long: "It reads the SessionStart hook's JSON on stdin, and in a fork records the conversation's id for " +
			"its directory, which claude session reads. Outside a fork it writes nothing. It exits 0 whatever " +
			"fails, so that no hook breaks a session.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := claude.Record(p.Machine, c.InOrStdin(), p.Getenv("CLAUDE_PROJECT_DIR")); err != nil {
				_, _ = fmt.Fprintln(c.ErrOrStderr(), "claude record:", err)
			}
			return nil
		},
	}
}

// claudeCommand returns a command of claude's that settles the parts of proc, for root and the
// guest's values.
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
