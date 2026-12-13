package lazygit_test

import (
	"os"
	"strings"
	"testing"
)

// The config's pager is delta (internal/lazygit), which the role installs from its package.
func TestDeltaComesFromItsPackage(t *testing.T) {
	lines, err := os.ReadFile("mise.guest.toml")
	if err != nil || !strings.Contains(string(lines), `"apt:git-delta" = "latest"`) {
		t.Errorf("mise.guest.toml names no package git-delta: %v", err)
	}
}
