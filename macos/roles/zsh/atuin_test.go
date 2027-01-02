package zsh_test

import (
	"os"
	"strings"
	"testing"
)

// atuin reads the config that every side reads, and the Mac's database stays at atuin's own path.
func TestZshWritesTheSharedAtuinConfig(t *testing.T) {
	t.Parallel()
	shared, err := os.ReadFile("../../../internal/shellcfg/atuin.toml")
	if err != nil {
		t.Fatal(err)
	}
	if ours, err := os.ReadFile("files/atuin.toml"); err != nil || string(ours) != string(shared) {
		t.Errorf("files/atuin.toml is not internal/shellcfg's atuin.toml: %v", err)
	}
	side, err := os.ReadFile("files/zshrc.side")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(side), "ATUIN_DB_PATH") {
		t.Error("files/zshrc.side moves atuin's database, which stays at atuin's own path on the Mac")
	}
}
