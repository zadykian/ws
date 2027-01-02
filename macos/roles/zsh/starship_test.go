package zsh_test

import (
	"os"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/shellcfg"
)

// ws's precmd reads $? as the command left it, so it comes first of the hooks. The side adds it
// before the zshrc's tools add theirs, and moves it ahead of those that ~/.zshrc added before.
func TestZshSideKeepsTheHookFirst(t *testing.T) {
	t.Parallel()
	side, err := os.ReadFile("files/zshrc.side")
	if err != nil {
		t.Fatal(err)
	}
	guard := strings.Index(string(side), "\n[[ -o interactive ]] || return\n")
	add := strings.Index(string(side), "\nadd-zsh-hook precmd ws_precmd\n")
	first := strings.Index(string(side), "\nprecmd_functions=(ws_precmd ${precmd_functions:#ws_precmd})\n")
	if guard < 0 || add < 0 || first < 0 || guard > add || add > first {
		t.Errorf("files/zshrc.side: the guard at %d, ws's hook added at %d and put first at %d; want that order",
			guard, add, first)
	}
	text, err := os.ReadFile("files/zshrc")
	if err != nil {
		t.Fatal(err)
	}
	rc := string(text)
	source := strings.Index(rc, "\nsource "+shellcfg.Side+"\n")
	for _, init := range []string{"atuin init zsh", "starship init zsh", "zsh-autosuggestions.zsh"} {
		if at := strings.Index(rc, init); source < 0 || at < source {
			t.Errorf("files/zshrc: the side at %d, %s at %d; want the side first", source, init, at)
		}
	}
	shared, err := os.ReadFile("../../../internal/shellcfg/starship.toml")
	if err != nil {
		t.Fatal(err)
	}
	if ours, err := os.ReadFile("files/starship.toml"); err != nil || string(ours) != string(shared) {
		t.Errorf("files/starship.toml is not internal/shellcfg's starship.toml: %v", err)
	}
}

// An agent's shell is not interactive, and takes the side's exports alone: each comes before the
// side's guard.
func TestZshSideExportsBeforeItsGuard(t *testing.T) {
	t.Parallel()
	side, err := os.ReadFile("files/zshrc.side")
	if err != nil {
		t.Fatal(err)
	}
	guard := strings.Index(string(side), "\n[[ -o interactive ]] || return\n")
	if last := strings.LastIndex(string(side), "export "); guard < 0 || last > guard {
		t.Errorf("files/zshrc.side: the guard at %d, its last export at %d; want the exports first", guard, last)
	}
}
