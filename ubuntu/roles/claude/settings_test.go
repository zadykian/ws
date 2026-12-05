package claude

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/internal/claudecfg"
	"github.com/zadykian/ws/internal/claudecfg/claudecfgtest"
	"github.com/zadykian/ws/ubuntu/values"
)

// A guest's set, developer, and the choices go into a new file, with both caps at the guest's cores.
func TestSettingsPartsAddTheDeveloperSet(t *testing.T) {
	cores := strconv.Itoa(claudecfg.Cores())
	a := account.Account{User: account.User{Name: "root", Home: "/root"}}
	parts := SettingsParts(values.Default(), a, effecttest.NewMachine(), nil, nil)
	var changes []string
	for _, p := range parts {
		got, err := p.Plan(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range got {
			changes = append(changes, c.String())
		}
	}
	want := "create /root/.claude/settings.json with: permissions.allow, permissions.deny, permissions.defaultMode, model, effortLevel, " +
		"theme, editorMode, autoCompactEnabled, autoUpdatesChannel, bashOutputMaxChars, outputStyle, autoCompactWindow, " +
		"awaySummaryEnabled, skipWorkflowUsageWarning, agentPushNotifEnabled, worktree.baseRef, cleanupPeriodDays=90, " +
		"env.CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS=" + cores + ", env.CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS=" + cores
	if !slices.Equal(changes, []string{want}) {
		t.Errorf("changes %q, want %q", changes, want)
	}
}

// mise merges the held keys and the choices into root's settings, from the shared files, which the
// sources reach through the guest's conf.d link.
func TestMiseMergesTheHeldKeysAndTheChoices(t *testing.T) {
	claudecfgtest.MergeEntries(t, "mise.guest.toml", "../../guest/mise/conf.d/claude")
}
