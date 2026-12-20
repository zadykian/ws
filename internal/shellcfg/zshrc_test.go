package shellcfg_test

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/internal/shellcfg"
)

// readZshrc gives the zshrc's lines that are not comments or blank, and its first line.
func readZshrc(t *testing.T) (first string, code []string) {
	t.Helper()
	text, err := os.ReadFile("zshrc")
	if err != nil {
		t.Fatal(err)
	}
	first, _, _ = strings.Cut(string(text), "\n")
	for line := range strings.Lines(string(text)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			code = append(code, line)
		}
	}
	return first, code
}

// at gives the index of the first line that holds part, or -1.
func at(code []string, part string) int {
	return slices.IndexFunc(code, func(line string) bool { return strings.Contains(line, part) })
}

// An agent's shell is not interactive: it takes the side's PATH and exports, and stops before the
// plugins, keys and prompt. The units that write the file refuse one whose first line lacks ws's mark.
func TestZshrcTakesTheSidesExportsBeforeItsGuard(t *testing.T) {
	t.Parallel()
	first, code := readZshrc(t)
	if first != "# "+file.Mark+", whose next run replaces any change made here." {
		t.Errorf("first line = %q, want ws's mark", first)
	}
	want := []string{"source " + shellcfg.Side, "[[ -o interactive ]] || return"}
	if len(code) < 2 || !slices.Equal(code[:2], want) {
		t.Errorf("the zshrc starts with %q, want %q", code[:min(2, len(code))], want)
	}
}

// Up walks the session's commands alone, as atuin keeps the history: no HISTFILE, which macOS's
// /etc/zshrc sets, so zsh reads and writes no file of its own.
func TestZshrcKeepsTheHistoryToTheSession(t *testing.T) {
	t.Parallel()
	_, code := readZshrc(t)
	unset := slices.Index(code, "unset HISTFILE")
	if unset < 0 || at(code, "HISTFILE=") >= 0 || at(code, "SAVEHIST") >= 0 {
		t.Errorf("the zshrc unsets HISTFILE at line %d, sets it at %d and SAVEHIST at %d; want an unset alone",
			unset, at(code, "HISTFILE="), at(code, "SAVEHIST"))
	}
	if slices.Index(code, "HISTSIZE=2000") < 0 {
		t.Error("the zshrc sets no HISTSIZE=2000, so Up walks zsh's default 30 commands")
	}
}

// compinit -i skips an insecure directory rather than ask at a shell's start, and Tab's menu matches
// either case.
func TestZshrcSetsTheCompletionMenu(t *testing.T) {
	t.Parallel()
	_, code := readZshrc(t)
	for _, line := range []string{
		"autoload -Uz compinit && compinit -i",
		"zstyle ':completion:*' menu select",
		"zstyle ':completion:*' matcher-list 'm:{[:lower:][:upper:]}={[:upper:][:lower:]}'",
	} {
		if !slices.Contains(code, line) {
			t.Errorf("the zshrc lacks %q", line)
		}
	}
}

// Home and End come as CSI or SS3 by the terminal's mode, or as terminfo names them, and Delete as
// CSI 3 ~. Ctrl+Left and Right move by a word.
func TestZshrcBindsHomeEndDeleteAndCtrlArrows(t *testing.T) {
	t.Parallel()
	_, code := readZshrc(t)
	for _, line := range []string{
		"bindkey -e",
		"for key in '^[[H' '^[OH' '^[[1~' $terminfo[khome]; do bindkey $key beginning-of-line; done",
		"for key in '^[[F' '^[OF' '^[[4~' $terminfo[kend]; do bindkey $key end-of-line; done",
		"for key in '^[[3~' $terminfo[kdch1]; do bindkey $key delete-char; done",
		"bindkey '^[[1;5D' backward-word",
		"bindkey '^[[1;5C' forward-word",
	} {
		if !slices.Contains(code, line) {
			t.Errorf("the zshrc lacks %q", line)
		}
	}
	if at(code, "up-line-or-beginning-search") >= 0 || at(code, "^[[A") >= 0 {
		t.Error("the zshrc binds Up, which stays zsh's walk of the history")
	}
}

// fzf's zsh lines restore zle at their end, which `zsh -lic` with no terminal refuses on stderr, and
// Zed's proxy needs a login shell that prints nothing.
func TestZshrcLoadsFzfOnATerminalAlone(t *testing.T) {
	t.Parallel()
	_, code := readZshrc(t)
	if i := at(code, "source <(fzf --zsh)"); i < 0 || !strings.HasPrefix(code[i], "[[ -t 0 ]] && ") {
		t.Errorf("the zshrc loads fzf's lines where no terminal is: want %q first, got line %d", "[[ -t 0 ]] && ", i)
	}
}

// fzf's zsh lines bind Ctrl+R unless FZF_CTRL_R_COMMAND is set and empty before them, and the key is
// atuin's, whose init follows. zsh's history keeps what atuin's filter drops, so atuin's search is
// zsh-autosuggestions' one strategy. Each tool reads the config that every side keeps.
func TestZshrcLeavesCtrlRToAtuin(t *testing.T) {
	t.Parallel()
	_, code := readZshrc(t)
	for _, line := range []string{
		"export FZF_DEFAULT_COMMAND='fd --type f --hidden --exclude .git'",
		"export FZF_CTRL_T_COMMAND=$FZF_DEFAULT_COMMAND",
		"export FZF_ALT_C_COMMAND='fd --type d --hidden --exclude .git'",
		"export ATUIN_CONFIG_DIR=" + shellcfg.AtuinDir,
		"export STARSHIP_CONFIG=" + shellcfg.Starship,
	} {
		if !slices.Contains(code, line) {
			t.Errorf("the zshrc lacks %q", line)
		}
	}
	unbind, fzf := slices.Index(code, "FZF_CTRL_R_COMMAND="), at(code, "source <(fzf --zsh)")
	zoxide, atuin := at(code, `eval "$(zoxide init zsh)"`), slices.Index(code, `eval "$(/usr/local/bin/atuin init zsh)"`)
	starship := at(code, `eval "$(/usr/local/bin/starship init zsh)"`)
	if unbind < 0 || zoxide < 0 || unbind > fzf || fzf > atuin || zoxide > atuin || atuin > starship {
		t.Errorf("the zshrc: Ctrl+R's clear at %d, fzf at %d, zoxide at %d, atuin's init at %d, starship's at %d; "+
			"want that order, zoxide before atuin", unbind, fzf, zoxide, atuin, starship)
	}
	if atuin < 0 || atuin+1 >= len(code) || code[atuin+1] != "ZSH_AUTOSUGGEST_STRATEGY=(atuin)" ||
		at(code[atuin+2:], "ZSH_AUTOSUGGEST_STRATEGY") >= 0 || at(code[:atuin], "ZSH_AUTOSUGGEST_STRATEGY") >= 0 {
		t.Error("the zshrc sets no ZSH_AUTOSUGGEST_STRATEGY=(atuin) right after atuin's init, alone, " +
			"so zsh-autosuggestions also suggests from zsh's own history")
	}
	if at(code, "ATUIN_DB_PATH") >= 0 {
		t.Error("the zshrc moves atuin's database, which is a side's own")
	}
}

// plugin matches a line that sources a plugin from where mise clones it.
var plugin = regexp.MustCompile(`^source \$ws_plugins/([a-z-]+)/([a-z-]+)\.zsh$`)

// The plugins come from ws's clones, zsh-syntax-highlighting last of all the lines, after every
// widget it would colour.
func TestZshrcSourcesThePluginsLast(t *testing.T) {
	t.Parallel()
	_, code := readZshrc(t)
	if !slices.Contains(code, "ws_plugins=$HOME/.local/share/ws/zsh") {
		t.Error("the zshrc's plugins are not those of ~/.local/share/ws/zsh")
	}
	var plugins []string
	for _, line := range code {
		if m := plugin.FindStringSubmatch(line); m != nil && m[1] == m[2] {
			plugins = append(plugins, m[1])
		}
	}
	if want := []string{"zsh-autosuggestions", "zsh-syntax-highlighting"}; !slices.Equal(plugins, want) {
		t.Errorf("the zshrc sources the plugins %q, want %q", plugins, want)
	}
	last := -1
	for i, line := range code {
		if strings.HasPrefix(line, "source ") || strings.Contains(line, " source ") || strings.Contains(line, "eval ") {
			last = i
		}
	}
	if last < 0 || code[last] != "source $ws_plugins/zsh-syntax-highlighting/zsh-syntax-highlighting.zsh" {
		t.Errorf("the zshrc's last source or eval is %q, want zsh-syntax-highlighting's", code[max(last, 0)])
	}
}
