package claude_test

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/claudecfg/claudecfgtest"
	"github.com/zadykian/ws/macos/roles/claude"
)

// The Mac's claude takes the readonly set, in the user's file under home.
func TestSettingsPickReadonly(t *testing.T) {
	t.Parallel()
	s := claude.Settings(effecttest.NewMachine(), "/Users/v")
	if s.Permissions != "readonly" || s.File.Path() != "/Users/v/.claude/settings.json" {
		t.Errorf("set %q in %s, want readonly in /Users/v/.claude/settings.json", s.Permissions, s.File.Path())
	}
	if _, err := s.Plan(t.Context()); err != nil {
		t.Errorf("plan: %v", err)
	}
}

// mise merges the held keys and the choices into the user's settings, and links the rules. Each
// source is a shared file, which it reaches through the Mac's conf.d link.
func TestMiseEntriesReachTheSharedFiles(t *testing.T) {
	t.Parallel()
	claudecfgtest.Dotfiles(t, "mise.macos.toml", "../../mise/conf.d/claude")
}
