package zsh_test

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/internal/shellcfg"
)

// starshipCopy is the lines of starship's copy.
func starshipCopy() (check, cp string) { return toolCopy("starship", misesStarship) }

func TestZshCopiesStarshipRootOwned(t *testing.T) {
	t.Parallel()
	check, cp := starshipCopy()
	m := effecttest.NewMachine()
	m.Results[check] = effecttest.Result{Err: exec.Command("sh", "-c", "exit 1").Run()}
	inPlace, _ := atuinCopy()
	m.Results[inPlace] = effecttest.Result{}
	m.Results[cp] = effecttest.Result{}
	m.After = map[string]map[string]effecttest.Result{cp: {check: {}}}
	units := macUnits(t, m)
	if _, err := step.Run(t.Context(), kind.Steps(units), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.Calls, "run "+check) || !slices.Contains(m.Calls, "root "+cp) {
		t.Errorf("calls = %q, want the check as the user and the copy through sudo", m.Calls)
	}
	m.Calls = nil
	for _, u := range units {
		if p, err := u.Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
			t.Errorf("%s: second plan = %v, %v; want none", u.Name, p.Changes, err)
		}
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "root ") }) {
		t.Errorf("a plan with the copy in place ran %q, want no sudo", m.Calls)
	}
}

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
