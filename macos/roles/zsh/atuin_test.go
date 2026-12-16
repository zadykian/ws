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

// fzf's lines would bind Ctrl+R where FZF_CTRL_R_COMMAND were unset, so atuin's init follows them
// and takes the key. zsh's history keeps what atuin's filter drops, so atuin's search is
// zsh-autosuggestions' one strategy, and atuin reads the config that the guest reads.
func TestZshrcStartsAtuinAfterFzf(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("files/zshrc")
	if err != nil {
		t.Fatal(err)
	}
	rc := string(text)
	if !strings.Contains(rc, "\nexport ATUIN_CONFIG_DIR="+shellcfg.AtuinDir+"\n") {
		t.Errorf("files/zshrc sets no ATUIN_CONFIG_DIR=%s", shellcfg.AtuinDir)
	}
	if strings.Contains(rc, "ATUIN_DB_PATH") {
		t.Error("files/zshrc moves atuin's database, which stays at atuin's own path on the Mac")
	}
	omz := strings.Index(rc, "source $ZSH/oh-my-zsh.sh")
	fzf := strings.Index(rc, "source <(fzf --zsh)")
	zoxide := strings.Index(rc, "zoxide init zsh")
	atuin := strings.Index(rc, `eval "$(/usr/local/bin/atuin init zsh)"`)
	starship := strings.Index(rc, "starship init zsh")
	if omz < 0 || fzf < 0 || zoxide < 0 || atuin < 0 || omz > fzf || fzf > atuin || zoxide > atuin || atuin > starship {
		t.Errorf("files/zshrc: oh-my-zsh at %d, fzf at %d, zoxide at %d, atuin's init at %d, starship's at %d; "+
			"want atuin's after the first three and before starship's", omz, fzf, zoxide, atuin, starship)
	}
	init := `eval "$(/usr/local/bin/atuin init zsh)"` + "\n    ZSH_AUTOSUGGEST_STRATEGY=(atuin)\n"
	if !strings.Contains(rc, init) || strings.Count(rc, "ZSH_AUTOSUGGEST_STRATEGY") != 1 {
		t.Error("files/zshrc sets no ZSH_AUTOSUGGEST_STRATEGY=(atuin) right after atuin's init, " +
			"so zsh-autosuggestions also suggests from zsh's own history")
	}
	shared, err := os.ReadFile("../../../internal/shellcfg/atuin.toml")
	if err != nil {
		t.Fatal(err)
	}
	if ours, err := os.ReadFile("files/atuin.toml"); err != nil || string(ours) != string(shared) {
		t.Errorf("files/atuin.toml is not internal/shellcfg's atuin.toml: %v", err)
	}
}
