package claudecfg

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"reflect"
	"slices"
	"testing"
)

// partOf is a file of files/settings: the keys it adds.
type partOf struct {
	Permissions struct{ Allow, Deny []string } `json:"permissions"`
}

func readPart(t *testing.T, name string) (partOf, map[string]any) {
	data, err := fs.ReadFile(os.DirFS("files/settings"), name)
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

// Each set is a file.
func TestTheSetsAreFiles(t *testing.T) {
	entries, err := fs.ReadDir(Files, "files/settings/permissions")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if want := []string{"developer.json", "readonly.json"}; !slices.Equal(names, want) {
		t.Errorf("sets %q, want %q", names, want)
	}
}

// readonly writes nothing, and developer refuses the usual pushes to main.
func TestTheSetsHoldWhatTheirNamesSay(t *testing.T) {
	readOnly, _ := readPart(t, "permissions/readonly.json")
	for _, rule := range []string{"Edit", "Write", "Bash(git:*)"} {
		if slices.Contains(readOnly.Permissions.Allow, rule) {
			t.Errorf("readonly allows %s", rule)
		}
	}
	if !slices.Contains(readOnly.Permissions.Allow, "Read") || len(readOnly.Permissions.Deny) != 0 {
		t.Errorf("readonly: %+v", readOnly)
	}
	developer, _ := readPart(t, "permissions/developer.json")
	if !slices.Contains(developer.Permissions.Allow, "Edit") || !slices.Contains(developer.Permissions.Deny, "Bash(git push * main)") {
		t.Errorf("developer: %+v", developer)
	}
	_, choices := readPart(t, "choices.json")
	if want := map[string]any{"model": "opus", "effortLevel": "xhigh", "theme": "dark", "editorMode": "normal",
		"autoCompactEnabled": true, "autoUpdatesChannel": "latest", "bashOutputMaxChars": 12000.0,
		"outputStyle": "Concise", "autoCompactWindow": 300000.0, "awaySummaryEnabled": false,
		"skipWorkflowUsageWarning": true, "agentPushNotifEnabled": true,
		"worktree":    map[string]any{"baseRef": "fresh"},
		"permissions": map[string]any{"defaultMode": "auto"},
	}; !reflect.DeepEqual(choices, want) {
		t.Errorf("choices %v, want %v", choices, want)
	}
}

// The held keys' source holds cleanupPeriodDays at KeepDays, which the history's cut takes too, and
// both caps at mise's count of the cores.
func TestTheHeldKeysTakeKeepDays(t *testing.T) {
	data, err := os.ReadFile("files/settings/held.json")
	if err != nil {
		t.Fatal(err)
	}
	var held struct {
		Days int               `json:"cleanupPeriodDays"`
		Env  map[string]string `json:"env"`
	}
	if err := json.Unmarshal(data, &held); err != nil {
		t.Fatal(err)
	}
	cores := "{{ num_cpus() }}"
	caps := map[string]string{"CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS": cores, "CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS": cores}
	if held.Days != KeepDays || !maps.Equal(held.Env, caps) {
		t.Errorf("held = %+v, want days %d and env %v", held, KeepDays, caps)
	}
}
