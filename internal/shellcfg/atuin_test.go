package shellcfg_test

import (
	"os"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/resource/file"
)

// atuin is what the tests read of atuin.toml. A key left out takes atuin's default, so each is a
// pointer.
type atuin struct {
	AutoSync      *bool    `toml:"auto_sync"`
	UpdateCheck   *bool    `toml:"update_check"`
	BindUpArrow   *bool    `toml:"bind_up_arrow"`
	SecretsFilter *bool    `toml:"secrets_filter"`
	SyncAddress   *string  `toml:"sync_address"`
	HistoryFilter []string `toml:"history_filter"`
}

func readAtuin(t *testing.T) (string, atuin) {
	t.Helper()
	text, err := os.ReadFile("atuin.toml")
	if err != nil {
		t.Fatal(err)
	}
	var c atuin
	if err := toml.Unmarshal(text, &c); err != nil {
		t.Fatal(err)
	}
	return string(text), c
}

// A guest takes no secret, so it holds no key of a sync: atuin syncs nothing and asks its server
// for no new version.
func TestAtuinSyncsNothing(t *testing.T) {
	t.Parallel()
	text, c := readAtuin(t)
	if c.AutoSync == nil || *c.AutoSync {
		t.Errorf("auto_sync = %v, want false", c.AutoSync)
	}
	if c.UpdateCheck == nil || *c.UpdateCheck {
		t.Errorf("update_check = %v, want false", c.UpdateCheck)
	}
	if c.SyncAddress != nil {
		t.Errorf("sync_address = %q, want none", *c.SyncAddress)
	}
	if c.SecretsFilter == nil || !*c.SecretsFilter {
		t.Errorf("secrets_filter = %v, want true", c.SecretsFilter)
	}
	// The units that write the file refuse to replace one whose first line lacks ws's mark.
	if first, _, _ := strings.Cut(text, "\n"); first != "# "+file.Mark+", whose next run replaces any change made here." {
		t.Errorf("first line = %q, want ws's mark", first)
	}
}

// Ctrl+R is atuin's on both sides, which atuin binds by default; Up stays ble.sh's and zsh's.
func TestAtuinLeavesUpToBleAndZsh(t *testing.T) {
	t.Parallel()
	text, c := readAtuin(t)
	if c.BindUpArrow == nil || *c.BindUpArrow {
		t.Errorf("bind_up_arrow = %v, want false", c.BindUpArrow)
	}
	if strings.Contains(text, "bind_ctrl_r") {
		t.Error("the file sets bind_ctrl_r, which must stay atuin's default, true")
	}
}
