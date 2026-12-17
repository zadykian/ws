package probe

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// merged gives a home whose settings.json holds the tree's readonly set, its choices, its days and
// the caps at 8 cores, as a bootstrap merges them, after change.
func merged(t *testing.T, change func(settings map[string]any)) string {
	t.Helper()
	files := "../../internal/claudecfg/files/settings"
	settings, err := object(filepath.Join(files, "choices.json"))
	if err != nil {
		t.Fatal(err)
	}
	rules, err := object(filepath.Join(files, "permissions/readonly.json"))
	if err != nil {
		t.Fatal(err)
	}
	held, err := object(filepath.Join(files, "held.json"))
	if err != nil {
		t.Fatal(err)
	}
	permissions, _ := settings["permissions"].(map[string]any)
	permissions["allow"] = append([]any{"Bash(ls -la:*)"}, lookup(rules, []string{"permissions", "allow"}).([]any)...)
	settings["cleanupPeriodDays"] = held["cleanupPeriodDays"]
	env := map[string]any{"OTHER": "1"}
	for name := range held["env"].(map[string]any) {
		env[name] = "8"
	}
	settings["env"] = env
	change(settings)
	b, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude/settings.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

func TestClaudeSettingsHoldWhatABootstrapMerges(t *testing.T) {
	t.Parallel()
	if err := ClaudeSettings("../..", merged(t, func(map[string]any) {}), "readonly", "8"); err != nil {
		t.Errorf("the merged settings: %v", err)
	}
	for name, c := range map[string]struct {
		change func(map[string]any)
		want   string
	}{
		"a rule lost": {func(s map[string]any) {
			s["permissions"].(map[string]any)["allow"] = []any{"Read"}
		}, `permissions.allow lacks "Bash(ls:*)" of the set readonly`},
		"another day count": {func(s map[string]any) { s["cleanupPeriodDays"] = 30 }, "cleanupPeriodDays: got 30, want 90"},
		"a cap of another count": {func(s map[string]any) {
			s["env"].(map[string]any)["CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS"] = "4"
		}, `env.CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS: got "4", want "8"`},
		"a cap missing":        {func(s map[string]any) { delete(s, "env") }, "env.CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS: got null"},
		"a choice changed":     {func(s map[string]any) { s["model"] = "sonnet" }, `[model]: got "sonnet", want "opus"`},
		"a nested choice lost": {func(s map[string]any) { s["worktree"] = map[string]any{} }, "[worktree baseRef]: got null"},
		"the mode changed": {func(s map[string]any) {
			s["permissions"].(map[string]any)["defaultMode"] = "plan"
		}, `[permissions defaultMode]: got "plan", want "auto"`},
	} {
		err := ClaudeSettings("../..", merged(t, c.change), "readonly", "8")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error that holds %q", name, err, c.want)
		}
	}
}

func TestClaudeSettingsComparesTheSetsDenies(t *testing.T) {
	t.Parallel()
	// The developer set denies what the readonly set leaves out, so the readonly merge lacks it.
	err := ClaudeSettings("../..", merged(t, func(map[string]any) {}), "developer", "8")
	if err == nil || !strings.Contains(err.Error(), "permissions.deny lacks") {
		t.Errorf("settings with none of the developer set's denies: got %v", err)
	}
}

func TestToolkitListsTheMarketplaceAndEachPluginOn(t *testing.T) {
	t.Parallel()
	var k toolkit
	if err := json.Unmarshal([]byte(`{"marketplace": {"name": "m", "source": "o/r"}, "plugins": ["a", "b"]}`), &k); err != nil {
		t.Fatal(err)
	}
	if err := k.listed(`[{"name": "other", "repo": "o/r"}, {"name": "m", "repo": "o/r"}]`); err != nil {
		t.Errorf("the marketplace listed: %v", err)
	}
	if err := k.listed(`[{"name": "m", "repo": "o/fork"}]`); err == nil {
		t.Error("a marketplace of another source passed")
	}
	on := `[{"id": "a@m", "scope": "user", "enabled": true}, {"id": "b@m", "scope": "user", "enabled": true}]`
	if err := k.on(on); err != nil {
		t.Errorf("both plugins on: %v", err)
	}
	for name, out := range map[string]string{
		"off":           `[{"id": "a@m", "scope": "user", "enabled": true}, {"id": "b@m", "scope": "user", "enabled": false}]`,
		"project scope": `[{"id": "a@m", "scope": "user", "enabled": true}, {"id": "b@m", "scope": "project", "enabled": true}]`,
		"missing":       `[{"id": "a@m", "scope": "user", "enabled": true}]`,
	} {
		err := k.on(out)
		if err == nil || !strings.Contains(err.Error(), "no plugin b@m on at user scope") {
			t.Errorf("plugin b %s: got %v", name, err)
		}
	}
}
