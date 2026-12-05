package claude

import (
	"context"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/ubuntu/values"
)

// A guest's set, developer, and the choices go into a new file.
func TestSettingsPartsAddTheDeveloperSet(t *testing.T) {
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
		"awaySummaryEnabled, skipWorkflowUsageWarning, agentPushNotifEnabled, worktree.baseRef, env.CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS, env.CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS, " +
		"cleanupPeriodDays=90"
	if !slices.Equal(changes, []string{want}) {
		t.Errorf("changes %q, want %q", changes, want)
	}
}
