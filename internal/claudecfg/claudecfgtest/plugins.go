package claudecfgtest

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// startScript finds the script of the unit state/claude-plugins in a spec, and pluginDir a
// directory below ~/.claude/plugins that the spec has it look for.
var (
	startScript = regexp.MustCompile(`(?s)\[state\.claude-plugins\].*?"-c", '([^']*)'`)
	pluginDir   = regexp.MustCompile(`((?:marketplaces|cache)/[^"{]+)"`)
)

// PluginsStart fails the test where a list of the role's spec f names other directories than the
// choices do. It fails where the spec's start of claude does other than it should too, by a claude
// that installs for the variable and the home's own settings alone.
func PluginsStart(t *testing.T, f string) {
	text, err := os.ReadFile(f) //nolint:gosec // a spec of the tree, which the test names
	if err != nil {
		t.Fatal(err)
	}
	want := pluginDirs(t, filepath.Join(filepath.Dir(f), sources, "settings/choices.json"))
	script := startScript.FindSubmatch(text)
	if script == nil {
		t.Fatalf("%s holds no start of claude", f)
	}
	lists := 0
	for line := range strings.Lines(string(text)) {
		var got []string
		for _, d := range pluginDir.FindAllStringSubmatch(line, -1) {
			got = append(got, d[1])
		}
		if len(got) == 0 {
			continue
		}
		lists++
		if !slices.Equal(got, want) {
			t.Errorf("%s: %.8s... looks for %q, and the choices name %q", f, line, got, want)
		}
	}
	if lists != 2 {
		t.Errorf("%s holds %d lists of directories, want the command's and the one that says it is due", f, lists)
	}
	home := t.TempDir()
	run := func(claude string, dirs ...string) (string, error) {
		effecttest.WriteProgram(t, filepath.Join(home, "claude"), "#!/bin/sh\n"+claude+"\n")
		cmd := exec.Command("sh", slices.Concat([]string{"-c", string(script[1]), "sh", filepath.Join(home, ".claude/plugins")}, dirs)...) //nolint:gosec // G204: the role's own script
		cmd.Env = []string{"PATH=" + home + ":/usr/bin:/bin", "HOME=" + home, "CLAUDE_CONFIG_DIR=/elsewhere"}
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := run("exit 3", want...); err == nil {
		t.Errorf("a claude that failed passed: %q", out)
	}
	install := `[ "$CLAUDE_CODE_SYNC_PLUGIN_INSTALL" != 1 ] || [ -n "$CLAUDE_CONFIG_DIR" ] ||
	{ mkdir -p "$HOME/.claude/plugins" && cd "$HOME/.claude/plugins" && mkdir -p ` + strings.Join(want, " ") + `; }`
	if out, err := run(install, want...); err != nil || out != "" {
		t.Errorf("out %q, %v; want each directory there with no word", out, err)
	}
	for _, lacked := range []string{"marketplaces/acme", "cache/zadykian/other"} {
		out, err := run(install, append(slices.Clone(want), lacked)...)
		if err == nil || strings.Count(out, "claude has no ") != 1 || !strings.Contains(out, filepath.Join(home, ".claude/plugins", lacked)+":") {
			t.Errorf("out %q, %v; want %s named, and it alone", out, err, lacked)
		}
	}
}

// pluginDirs are the directories below ~/.claude/plugins that claude makes for the choices at path:
// the marketplace's clone, then each plugin's.
func pluginDirs(t *testing.T, path string) []string {
	text, err := os.ReadFile(path) //nolint:gosec // claude's choices, which the caller names
	if err != nil {
		t.Fatal(err)
	}
	var choices struct {
		Marketplaces map[string]any  `json:"extraKnownMarketplaces"`
		Plugins      map[string]bool `json:"enabledPlugins"`
	}
	if err := json.Unmarshal(text, &choices); err != nil {
		t.Fatal(err)
	}
	var markets, plugins []string
	for name := range choices.Marketplaces {
		markets = append(markets, "marketplaces/"+name)
	}
	for id := range choices.Plugins {
		name, market, _ := strings.Cut(id, "@")
		plugins = append(plugins, "cache/"+market+"/"+name)
	}
	slices.Sort(markets)
	slices.Sort(plugins)
	return slices.Concat(markets, plugins)
}
