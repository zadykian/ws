package claude

import (
	"context"
	"encoding/json"
	"io/fs"
	"reflect"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/ubuntu/values"
)

// partOf is a file of files/settings: the keys it adds.
type partOf struct {
	Permissions struct{ Allow, Deny []string } `json:"permissions"`
}

func readPart(t *testing.T, name string) (partOf, map[string]any) {
	data, err := fs.ReadFile(settingsFiles, "files/settings/"+name)
	if err != nil {
		t.Fatal(err)
	}
	var p partOf
	var keys map[string]any
	if err := json.Unmarshal(data, &p); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if err := json.Unmarshal(data, &keys); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return p, keys
}

// Each set is a file, and each name WS_CLAUDE_PERMISSIONS takes has one.
func TestTheSetsAreTheValuesNames(t *testing.T) {
	entries, err := fs.ReadDir(settingsFiles, "files/settings/permissions")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if want := []string{"developer.json", "none.json", "read-only.json"}; !slices.Equal(names, want) {
		t.Errorf("sets %q, want %q", names, want)
	}
	for _, name := range []string{"read-only", "developer", "none"} {
		if _, err := values.Parse([]byte("WS_CLAUDE_PERMISSIONS: " + name + "\n")); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// read-only writes nothing, developer refuses the usual pushes to main, and none adds no key.
func TestTheSetsHoldWhatTheirNamesSay(t *testing.T) {
	readOnly, _ := readPart(t, "permissions/read-only.json")
	for _, rule := range []string{"Edit", "Write", "Bash(git:*)"} {
		if slices.Contains(readOnly.Permissions.Allow, rule) {
			t.Errorf("read-only allows %s", rule)
		}
	}
	if !slices.Contains(readOnly.Permissions.Allow, "Read") || len(readOnly.Permissions.Deny) != 0 {
		t.Errorf("read-only: %+v", readOnly)
	}
	developer, _ := readPart(t, "permissions/developer.json")
	if !slices.Contains(developer.Permissions.Allow, "Edit") || !slices.Contains(developer.Permissions.Deny, "Bash(git push * main)") {
		t.Errorf("developer: %+v", developer)
	}
	if _, keys := readPart(t, "permissions/none.json"); len(keys) != 0 {
		t.Errorf("none adds %v", keys)
	}
	_, choices := readPart(t, "choices.json")
	if want := map[string]any{"model": "opus", "effortLevel": "xhigh", "theme": "dark", "editorMode": "normal",
		"autoCompactEnabled": true, "autoUpdatesChannel": "latest", "bashOutputMaxChars": 12000.0,
		"outputStyle": "Concise", "autoCompactWindow": 300000.0, "awaySummaryEnabled": false,
		"skipWorkflowUsageWarning": true, "agentPushNotifEnabled": true,
		"worktree":    map[string]any{"baseRef": "fresh"},
		"permissions": map[string]any{"defaultMode": "auto"},
		"env":         map[string]any{"CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS": "8", "CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS": "8"},
	}; !reflect.DeepEqual(choices, want) {
		t.Errorf("choices %v, want %v", choices, want)
	}
}

// The default set and the choices go into a new file.
func TestSettingsPartsAddTheDefaultSet(t *testing.T) {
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
	want := "create /root/.claude/settings.json with: permissions.allow, permissions.defaultMode, model, effortLevel, " +
		"theme, editorMode, autoCompactEnabled, autoUpdatesChannel, bashOutputMaxChars, outputStyle, autoCompactWindow, " +
		"awaySummaryEnabled, skipWorkflowUsageWarning, agentPushNotifEnabled, worktree.baseRef, env.CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS, env.CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS"
	if !slices.Equal(changes, []string{want}) {
		t.Errorf("changes %q, want %q", changes, want)
	}
}
