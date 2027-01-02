package claude_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/claudecfg/claudecfgtest"
)

// The unit's start of claude installs the plugins, and fails where the toolkit's marketplace is
// not there after it.
func TestPluginsStartFetchesTheToolkit(t *testing.T) {
	t.Parallel()
	claudecfgtest.PluginsStart(t, "units.toml.tmpl")
}

// TestPluginsCheckWaitsForClaude runs the check's script before the cask has brought claude, before
// claude has the marketplace and each plugin, and after. A failure in the first state would end
// setup's first run.
func TestPluginsCheckWaitsForClaude(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		State map[string]struct {
			Run struct{ Check []string }
		}
	}
	if err := toml.Unmarshal(text, &spec); err != nil {
		t.Fatal(err)
	}
	check := spec.State["claude-plugins"].Run.Check
	if len(check) < 8 || check[4] != "/opt/homebrew/bin/claude" {
		t.Fatalf("check = %q, want a script, the cask's claude, and the directories of a marketplace and its plugins", check)
	}
	dir := t.TempDir()
	claude, wanted := filepath.Join(dir, "claude"), check[6:]
	passes := func() bool {
		return exec.Command("sh", slices.Concat([]string{"-c", check[2], "sh", claude, dir}, wanted)...).Run() == nil //nolint:gosec // G204: the role's own script
	}
	if !passes() {
		t.Error("the check failed with no claude on the Mac")
	}
	effecttest.WriteProgram(t, claude, "#!/bin/sh\n")
	for _, d := range wanted {
		if passes() {
			t.Errorf("the check passed with claude there and no %s", d)
		}
		if err := os.MkdirAll(filepath.Join(dir, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if !passes() {
		t.Error("the check failed with claude, the marketplace and its plugins there")
	}
}
