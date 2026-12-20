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
)

// atuin's copy is root's, as starship's, as root runs no file of the user's. The check alone runs
// as the user, so a run with the copy in place asks no password.
func TestZshCopiesAtuinRootOwned(t *testing.T) {
	t.Parallel()
	check, cp := atuinCopy()
	m := effecttest.NewMachine()
	m.Results[check] = effecttest.Result{Err: exec.Command("sh", "-c", "exit 1").Run()}
	m.Results[cp] = effecttest.Result{}
	m.After = map[string]map[string]effecttest.Result{cp: {check: {}}}
	inPlace, _ := starshipCopy()
	m.Results[inPlace] = effecttest.Result{}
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
