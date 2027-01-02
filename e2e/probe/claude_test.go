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

func TestToolkitListsTheMarketplaceAndLoadsEachPlugin(t *testing.T) {
	t.Parallel()
	var k toolkit
	if err := json.Unmarshal([]byte(`{"extraKnownMarketplaces": {"m": {"source": {"source": "github", "repo": "o/r"}}},
		"enabledPlugins": {"a@m": true, "b@m": true}}`), &k); err != nil {
		t.Fatal(err)
	}
	if err := k.listed(`[{"name": "other", "repo": "o/r"}, {"name": "m", "repo": "o/r"}]`); err != nil {
		t.Errorf("the marketplace listed: %v", err)
	}
	if err := k.listed(`[{"name": "m", "repo": "o/fork"}]`); err == nil {
		t.Error("a marketplace of another source passed")
	}
	const other = `{"type": "system", "subtype": "hook_started"}` + "\n"
	start := func(plugins string) string {
		return other + `{"type": "system", "subtype": "init", "plugins": [` + plugins + "]}\n" + `{"type": "result"}` + "\n"
	}
	const a, b = `{"name": "a", "source": "a@m"}`, `{"name": "b", "source": "b@m"}`
	if err := k.loaded(start(a + ", " + b)); err != nil {
		t.Errorf("both plugins loaded: %v", err)
	}
	for out, want := range map[string]string{
		start(a): "loaded no plugin b@m",
		start(a + `, {"name": "b", "source": "b@other"}`): "loaded no plugin b@m",
		other:          "no init line",
		"Total cost\n": "stream-json",
	} {
		if err := k.loaded(out); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want an error that holds %q", out, err, want)
		}
	}
}
