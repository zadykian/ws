package claudecfg

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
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
	t.Parallel()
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

// readonly's rules admit no write, and developer's refuse the usual pushes to main.
func TestTheSetsHoldWhatTheirNamesSay(t *testing.T) {
	t.Parallel()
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
}

// covers says whether the rule by admits each command that rule admits. It does where they are
// the same, or where by is a Bash rule whose prefix starts rule's: Bash(git:*) covers
// Bash(git status:*).
func covers(by, rule string) bool {
	prefix, ok := strings.CutSuffix(by, ":*)")
	return by == rule || ok && strings.HasPrefix(prefix, "Bash(") && strings.HasPrefix(rule, prefix+" ")
}

// developer admits what readonly does, so a guest lacks no rule of the Mac's.
func TestDeveloperCoversReadonly(t *testing.T) {
	t.Parallel()
	readOnly, _ := readPart(t, "permissions/readonly.json")
	developer, _ := readPart(t, "permissions/developer.json")
	for _, rule := range readOnly.Permissions.Allow {
		if !slices.ContainsFunc(developer.Permissions.Allow, func(by string) bool { return covers(by, rule) }) {
			t.Errorf("no rule of developer covers readonly's %s", rule)
		}
	}
}

// A rule that another of its set covers adds nothing.
func TestNoRuleOfASetCoversAnother(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"readonly", "developer"} {
		set, _ := readPart(t, "permissions/"+name+".json")
		for _, rules := range [][]string{set.Permissions.Allow, set.Permissions.Deny} {
			for i, rule := range rules {
				for j, by := range rules {
					if i != j && covers(by, rule) {
						t.Errorf("%s: %s covers %s", name, by, rule)
					}
				}
			}
		}
	}
}

// The choices hold no rule of a set: their permissions hold defaultMode alone.
func TestTheChoicesHoldNoRule(t *testing.T) {
	t.Parallel()
	_, choices := readPart(t, "choices.json")
	permissions, _ := choices["permissions"].(map[string]any)
	if keys := slices.Sorted(maps.Keys(permissions)); !slices.Equal(keys, []string{"defaultMode"}) {
		t.Errorf("the choices' permissions hold %q, want defaultMode alone", keys)
	}
}

// The choices name the toolkit's marketplace alone, and turn on plugins of it alone: claude loads none
// whose id names another.
func TestTheChoicesTurnOnTheToolkitsPlugins(t *testing.T) {
	t.Parallel()
	_, choices := readPart(t, "choices.json")
	markets, _ := choices["extraKnownMarketplaces"].(map[string]any)
	if names := slices.Collect(maps.Keys(markets)); !slices.Equal(names, []string{Toolkit}) {
		t.Fatalf("the choices name the marketplaces %q, want %s alone", names, Toolkit)
	}
	plugins, _ := choices["enabledPlugins"].(map[string]any)
	if len(plugins) == 0 {
		t.Error("the choices turn on no plugin")
	}
	for id, on := range plugins {
		_, market, _ := strings.Cut(id, "@")
		if _, known := markets[market]; !known || on != true {
			t.Errorf("the choices set the plugin %s to %v, want it on and from %v", id, on, slices.Collect(maps.Keys(markets)))
		}
	}
}

// The held keys' source holds cleanupPeriodDays at KeepDays, which the history's cut takes too, and
// both caps at mise's count of the cores.
func TestTheHeldKeysTakeKeepDays(t *testing.T) {
	t.Parallel()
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
