package guest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// keysScript is what the keys' interactive zsh runs, in the case's repository, and prints to the
// file %[1]s. Ctrl+T and Alt+C list by fd, which skips .git and what git ignores.
const keysScript = `{
    bindkey '^T'; bindkey '\ec'; bindkey '^R'; bindkey '^I'; whence -w z
    print -r "strategy=${(j:,:)ZSH_AUTOSUGGEST_STRATEGY}"
    bindkey | grep -q atuin-up-search && print -r up=atuin
    print -r "files=$(eval "$FZF_CTRL_T_COMMAND" | sort | paste -sd , -)"
    print -r "dirs=$(eval "$FZF_ALT_C_COMMAND" | sort | paste -sd , -)"
    bindkey '^[[H'; bindkey "$terminfo[khome]"; bindkey '^[[3~'; bindkey '^[[1;5C'
    bindkey '^[[A'; bindkey "$terminfo[kcuu1]"
    whence -w _zsh_autosuggest_start _zsh_highlight compdef
    print -r "starship=$+functions[prompt_starship_precmd] atuin=$(( ${preexec_functions[(I)_atuin_preexec]} > 0 ))"
} >%[1]q 2>&1
`

// keys checks fzf's keys and completion, zoxide's z, atuin's Ctrl+R and the zshrc's own keys. It
// runs an interactive zsh under a pty, as a terminal's. fzf's lines leave Ctrl+R to atuin, which
// leaves Up to zsh and is zsh-autosuggestions' one strategy. The prompt's hook and atuin's are in
// place.
func keys(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	dir, err := os.MkdirTemp("", "ws-keys.")
	e2e.Fatal(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	repo := filepath.Join(dir, "repo")
	for _, sub := range []string{"", "sub", "gone"} {
		e2e.Fatal(t, os.Mkdir(filepath.Join(repo, sub), 0o750))
	}
	e2e.Fatal(t, e2e.Run(ctx, "git", "-C", repo, "init", "-q").Exits(0))
	for name, body := range map[string]string{".gitignore": "ignored\ngone/\n", "kept": "", "ignored": ""} {
		e2e.Fatal(t, os.WriteFile(filepath.Join(repo, name), []byte(body), 0o644)) //nolint:gosec // a file of the case's own repository
	}
	out := filepath.Join(dir, "out")
	script := filepath.Join(dir, "keys.zsh")
	e2e.Fatal(t, os.WriteFile(script, []byte(fmt.Sprintf(keysScript, out)), 0o644)) //nolint:gosec // the case's own script
	// script prints the session, which the case drops.
	e2e.Must(t, "an interactive zsh runs the keys' script under a pty", func(ctx context.Context) error {
		return e2e.Cmd{Args: append(slices.Clone(asRoot), "TERM=xterm-256color", "script", "-qec", "zsh -i "+script, "/dev/null"),
			Dir: repo, Show: io.Discard}.Run(ctx).Exits(0)
	})
	for _, c := range []struct{ name, line string }{
		{"Ctrl+T pastes a path that fzf picks", `"^T" fzf-file-widget`},
		{"Alt+C enters a directory that fzf picks", `"^[c" fzf-cd-widget`},
		{"** then Tab completes a path that fzf picks", `"^I" fzf-completion`},
		{"z is zoxide's", `z: function`},
		{"Ctrl+R searches atuin's history", `"^R" atuin-search`},
		{"zsh-autosuggestions suggests from atuin alone", `strategy=atuin`},
		{"Home goes to the line's start, as the terminal sends it", `"^[[H" beginning-of-line`},
		{"Home goes to the line's start, as terminfo names it", `"^[OH" beginning-of-line`},
		{"Delete deletes the character under the cursor", `"^[[3~" delete-char`},
		{"Ctrl+Right moves a word", `"^[[1;5C" forward-word`},
		{"Up walks the session's history, as the terminal sends it", `"^[[A" up-line-or-history`},
		{"Up walks the session's history, as terminfo names it", `"^[OA" up-line-or-history`},
		{"zsh-autosuggestions is loaded", `_zsh_autosuggest_start: function`},
		{"zsh-syntax-highlighting is loaded", `_zsh_highlight: function`},
		{"compinit ran", `compdef: function`},
		{"starship draws the prompt, and atuin keeps the history", `starship=1 atuin=1`},
		{"fzf's files are fd's, less what git ignores", `files=.gitignore,kept`},
		{"fzf's directories are fd's, less what git ignores", `dirs=sub/`},
	} {
		e2e.Check(t, c.name, lineIn(out, regexp.MustCompile("^"+regexp.QuoteMeta(c.line)+"$")))
	}
	e2e.Check(t, "Up stays zsh's", func(ctx context.Context) error {
		if err := lineIn(out, regexp.MustCompile(`^up=atuin$`))(ctx); err == nil {
			return errors.New("atuin binds Up")
		}
		return nil
	})
}

// firstShells starts two interactive zshs at once with no completion dump. Each runs the line typed
// into it before its prompt, as Rex types a forked pane's line. compinit writes its dump by a
// rename, so neither breaks the other's.
func firstShells(t *testing.T) {
	t.Helper()
	dumps, err := filepath.Glob("/root/.zcompdump*")
	e2e.Fatal(t, err)
	for _, dump := range dumps {
		e2e.Fatal(t, os.Remove(dump))
	}
	dir, err := os.MkdirTemp("", "ws-first.")
	e2e.Fatal(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	e2e.Check(t, "two first shells at once each run the line typed into it", func(ctx context.Context) error {
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i := range errs {
			out := filepath.Join(dir, fmt.Sprint("out", i))
			wg.Go(func() {
				typed := fmt.Sprintf("print -r -- typed-%d >%s\nexit\n", i, out)
				r := e2e.Cmd{Args: append(slices.Clone(asRoot), "TERM=xterm-256color", "script", "-qec", "zsh -i", "/dev/null"),
					Stdin: strings.NewReader(typed), Show: io.Discard}.Run(ctx)
				if errs[i] = r.Exits(0); errs[i] == nil {
					errs[i] = lineIn(out, regexp.MustCompile(fmt.Sprintf("^typed-%d$", i)))(ctx)
				}
			})
		}
		wg.Wait()
		return errors.Join(errs...)
	})
}
