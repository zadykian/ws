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

// oh-my-zsh's theme would set the prompt over starship's, so the zshrc empties it. starship starts
// after oh-my-zsh, from the config that the unit writes. ws's hook stays first of the precmd hooks.
func TestZshrcStartsStarshipAfterOhMyZsh(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("files/zshrc")
	if err != nil {
		t.Fatal(err)
	}
	rc := string(text)
	for _, line := range []string{`ZSH_THEME=""`, "export STARSHIP_CONFIG=" + shellcfg.Starship} {
		if !strings.Contains(rc, line) {
			t.Errorf("files/zshrc lacks %q", line)
		}
	}
	omz := strings.Index(rc, "source $ZSH/oh-my-zsh.sh")
	init := strings.Index(rc, `eval "$(/usr/local/bin/starship init zsh)"`)
	first := strings.Index(rc, "precmd_functions=(ws_precmd ")
	if omz < 0 || init < 0 || first < 0 || omz > init || init > first {
		t.Errorf("files/zshrc: oh-my-zsh at %d, starship's init at %d, ws's hook put first at %d; want that order",
			omz, init, first)
	}
	shared, err := os.ReadFile("../../../internal/shellcfg/starship.toml")
	if err != nil {
		t.Fatal(err)
	}
	if ours, err := os.ReadFile("files/starship.toml"); err != nil || string(ours) != string(shared) {
		t.Errorf("files/starship.toml is not internal/shellcfg's starship.toml: %v", err)
	}
}
