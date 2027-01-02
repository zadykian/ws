package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// ref matches the commit that a line of mise.macos.toml pins a clone at.
var ref = regexp.MustCompile(`.*ref = "([0-9a-f]{40})".*`)

// zsh checks the zshrc, its side, the plugins, starship, fzf, zoxide and atuin that an interactive
// zsh loads. It checks the shell's completion, keys and history, and the resets before each prompt.
func (m *mac) zsh(t *testing.T) {
	ctx := t.Context()
	e2e.Error(t, same("/etc/ws/zshrc", "internal/shellcfg/zshrc"))
	e2e.Error(t, same("/etc/ws/zshrc.side", "macos/roles/zsh/files/zshrc.side"))
	if err := lastLine(m.home+"/.zshrc", "source /etc/ws/zshrc"); err != nil {
		e2e.Error(t, fmt.Errorf("~/.zshrc does not end with the line that sources the zshrc: %w", err))
	}
	for _, clone := range []string{".local/share/ws/zsh/zsh-autosuggestions", ".local/share/ws/zsh/zsh-syntax-highlighting"} {
		e2e.Error(t, m.pinned(ctx, clone))
	}

	// An interactive zsh with only a home loads both plugins and compinit, with Tab's menu and
	// matches of either case. It binds Home, End, Delete and Ctrl+Left/Right, and has ~/.local/bin
	// first on PATH.
	if err := m.interactive(ctx, "-ic", `
    alias genpass >/dev/null &&
        whence -w _zsh_autosuggest_start >/dev/null && whence -w _zsh_highlight >/dev/null &&
        whence -w compdef >/dev/null && zstyle -s ':completion:*' menu menu && [[ $menu == select ]] &&
        zstyle -s ':completion:*' matcher-list match && [[ $match == 'm:{[:lower:][:upper:]}={[:upper:][:lower:]}' ]] &&
        [[ $(bindkey '^[[H') == *' beginning-of-line' && $(bindkey '^[[F') == *' end-of-line' ]] &&
        [[ $(bindkey '^[[3~') == *' delete-char' && $(bindkey '^[[1;5D') == *' backward-word' ]] &&
        [[ $(bindkey '^[[1;5C') == *' forward-word' && $(bindkey '^[[A') == *' up-line-or-history' ]] &&
        [[ ${path[1]} == $HOME/.local/bin ]]`).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("zsh -i lacks a plugin, compinit, the menu, a key, the alias or ~/.local/bin first on PATH: %w", err))
	}
	e2e.Error(t, m.sessionHistory(ctx))
	// A login zsh, whose PATH is the system's, edits by the fresh role's wrapper.
	if err := m.interactive(ctx, "-lic", `
    [[ $EDITOR == fresh && $VISUAL == fresh && $(whence -p fresh) == /usr/local/bin/fresh ]]`).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("zsh -li's EDITOR or VISUAL is not fresh, or fresh is not /usr/local/bin/fresh: %w", err))
	}

	// starship is mise's, root's and 0755. It reads ws's config, which the zshrc names, with no
	// warning: it warns of a key it does not know on stderr and still exits 0.
	e2e.Error(t, rootsCopy(ctx, "starship"))
	config := exported("STARSHIP_CONFIG")
	if err := same(config, "internal/shellcfg/starship.toml"); err != nil {
		e2e.Error(t, fmt.Errorf("the zshrc's starship config %q is not ws's: %w", config, err))
	} else {
		r := e2e.Run(ctx, "env", "STARSHIP_CONFIG="+config, "/usr/local/bin/starship", "print-config")
		if err := r.Exits(0); err != nil || r.Stderr != "" {
			e2e.Error(t, errors.Join(fmt.Errorf("starship warns of the zshrc's config: %s", r.Stderr), err))
		}
	}
	// atuin is mise's, root's and 0755, as starship. It reads ws's config, where the zshrc names it.
	e2e.Error(t, rootsCopy(ctx, "atuin"))
	config = exported("ATUIN_CONFIG_DIR") + "/config.toml"
	if err := same(config, "internal/shellcfg/atuin.toml"); err != nil {
		e2e.Error(t, fmt.Errorf("the zshrc's atuin config %q is not ws's: %w", config, err))
	}

	// An interactive zsh runs starship's hook after ws's, which stays first, where $? is the
	// command's.
	if err := m.interactive(ctx, "-ic", `
    [[ ${precmd_functions[1]} == ws_precmd ]] &&
        ((${precmd_functions[(I)prompt_starship_precmd]} > 1))`).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("zsh -i lacks starship's hook after ws_precmd: %w", err))
	}

	m.zshKeys(t)
	// No server listens on port 1, so the refused ssh exits 255, as a dropped one does.
	for _, c := range []struct {
		command string
		screens int
	}{{"ssh -F /dev/null -o BatchMode=yes -p 1 127.0.0.1", 1}, {"(exit 255)", 0}, {"true", 0}} {
		e2e.Error(t, prompts(ctx, c.command, c.screens))
	}
	// A new shell asks a person nothing.
	r := joined(ctx, "env", "-i", "HOME="+m.home, "zsh", "-ic", ":")
	if err := r.Ended(); err != nil {
		e2e.Error(t, err)
	} else if line := asked(r.Stdout); line != "" {
		e2e.Error(t, fmt.Errorf("a new zsh -i asks %q, want no question", line))
	}
}

// asks matches what zsh prints where it would ask a person. That is compinit's question of insecure
// directories or files, or zsh-newuser-install's screen for a home with no startup files.
var asks = regexp.MustCompile(`(?i)insecure (directories|files)|zsh-newuser-install|no zsh startup files`)

// sessionHistory holds where zsh -i keeps its commands to the session. Up reaches the last one, and
// ~/.zsh_history, which macOS's /etc/zshrc names, holds none of them after the shell's exit.
func (m *mac) sessionHistory(ctx context.Context) error {
	marker := fmt.Sprintf("ws-history-%d", os.Getpid())
	input := ": " + marker + "\nprint -r -- \"histfile=${+HISTFILE} last=$(fc -ln -1)\"\nexit 0\n"
	r := e2e.Cmd{Args: []string{"env", "-i", "HOME=" + m.home, "zsh", "-i"}, Stdin: strings.NewReader(input),
		Show: io.Discard}.Run(ctx)
	if err := r.Exits(0); err != nil {
		return err
	}
	// ws's precmd prints the resets before each prompt, with no newline: the line starts after them.
	if !strings.Contains(r.Stdout, "histfile=0 last=: "+marker+"\n") {
		return fmt.Errorf("zsh -i sets HISTFILE, or its history lacks its last command: %q", r.Stdout)
	}
	if text, err := read(m.home + "/.zsh_history"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	} else if strings.Contains(text, marker) {
		return fmt.Errorf("~/.zsh_history holds %q, a command of a shell that ws's zshrc ran", marker)
	}
	return nil
}

// asked gives the first line of the output that asks, or nothing.
func asked(out string) string {
	for line := range strings.Lines(out) {
		if asks.MatchString(line) {
			return strings.TrimSuffix(line, "\n")
		}
	}
	return ""
}

// pinned holds where the clone in the home is at the commit that mise.macos.toml names for it.
func (m *mac) pinned(ctx context.Context, clone string) error {
	text, err := read("macos/roles/zsh/mise.macos.toml")
	if err != nil {
		return err
	}
	var want []string
	for line := range strings.Lines(text) {
		if strings.Contains(line, `"~/`+clone+`"`) {
			want = append(want, ref.ReplaceAllString(strings.TrimSuffix(line, "\n"), "$1"))
		}
	}
	head := e2e.Run(ctx, "git", "-C", m.home+"/"+clone, "rev-parse", "HEAD")
	if err := head.Ended(); err != nil {
		return err
	}
	if len(want) == 0 || head.Text() != strings.Join(want, "\n") {
		return fmt.Errorf("~/%s is at %q, not at the commit %q of macos/roles/zsh/mise.macos.toml", clone, head.Text(), want)
	}
	return nil
}

// interactive runs the script in zsh with only a home, with the flags that make it interactive or
// a login shell too, and no input.
func (m *mac) interactive(ctx context.Context, flags, script string) e2e.Result {
	return e2e.Run(ctx, "env", "-i", "HOME="+m.home, "zsh", flags, script)
}

// rootsCopy holds where /usr/local/bin's copy of the tool is mise's, root's and 0755.
func rootsCopy(ctx context.Context, tool string) error {
	file := "/usr/local/bin/" + tool
	from, err := which(ctx, tool)
	if err == nil {
		err = same(file, from)
	}
	if err == nil {
		err = stats(ctx, file, "%u:%g:%Lp", "0:0:755")
	}
	if err != nil {
		return fmt.Errorf("%s is not mise's %s, root's and 0755: %w", file, tool, err)
	}
	return nil
}

// exported gives the values that the zshrc's export lines give the variable, a line each.
func exported(name string) string {
	text, _ := read("/etc/ws/zshrc")
	var values []string
	for line := range strings.Lines(text) {
		if value, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), "export "+name+"="); ok {
			values = append(values, value)
		}
	}
	return strings.Join(values, "\n")
}

// zshKeys checks fzf's keys and completion, zoxide's z and atuin's Ctrl+R, in a login zsh: it finds
// Homebrew's formulae by /etc/paths.d. The fzf lines leave Ctrl+R to atuin, which leaves Up to zsh
// and is zsh-autosuggestions' one strategy. Ctrl+T and Alt+C list by fd, which skips .git and what
// git ignores. macOS's script gives the zsh a pty, as a terminal does, since the zshrc loads fzf's
// keys on a terminal alone. The lines go to a file, apart from the pty's own output.
func (m *mac) zshKeys(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	for _, sub := range []string{"sub", "gone"} {
		e2e.Fatal(t, os.Mkdir(dir+"/"+sub, 0o700))
	}
	e2e.Fatal(t, e2e.Run(ctx, "git", "-C", dir, "init", "-q").Exits(0))
	e2e.Fatal(t, os.WriteFile(dir+"/.gitignore", []byte("ignored\ngone/\n"), 0o600))
	for _, file := range []string{"kept", "ignored"} {
		e2e.Fatal(t, os.WriteFile(dir+"/"+file, nil, 0o600))
	}
	script := `
    bindkey "^T"; bindkey "\ec"; bindkey "^R"; bindkey "^I"; whence -w z
    print -r "strategy=${(j:,:)ZSH_AUTOSUGGEST_STRATEGY}"
    bindkey | grep -q atuin-up-search && print -r up=atuin
    print -r "files=$(eval "$FZF_CTRL_T_COMMAND" | sort | paste -sd , -)"
    print -r "dirs=$(eval "$FZF_ALT_C_COMMAND" | sort | paste -sd , -)"`
	lines := t.TempDir() + "/keys"
	r := e2e.Cmd{Args: []string{"env", "-i", "HOME=" + m.home, "TERM=xterm-256color", "script", "-q", "/dev/null",
		"zsh", "-lic", "{" + script + "\n} >'" + lines + "'"}, Dir: dir, Show: io.Discard}.Run(ctx)
	e2e.Error(t, r.Ended())
	out := ""
	if r.Code == 0 {
		var err error
		out, err = read(lines)
		e2e.Error(t, err)
	}
	if !lineIn(out, `"^T" fzf-file-widget`) || !lineIn(out, `"^[c" fzf-cd-widget`) || !lineIn(out, `"^I" fzf-completion`) ||
		strings.Contains(out, "fzf-history-widget") || !lineIn(out, "z: function") {
		e2e.Error(t, fmt.Errorf("zsh -li lacks fzf's Ctrl+T, Alt+C or Tab, or zoxide's z, or gives fzf Ctrl+R: %s", out))
	}
	if !lineIn(out, `"^R" atuin-search`) || !lineIn(out, "strategy=atuin") || lineIn(out, "up=atuin") {
		e2e.Error(t, fmt.Errorf("zsh -li lacks atuin's Ctrl+R, suggests from more than atuin, or gives it Up: %s", out))
	}
	if !lineIn(out, "files=.gitignore,kept") || !lineIn(out, "dirs=sub/") {
		e2e.Error(t, fmt.Errorf("fzf's lists are not fd's, less what git ignores: %s", out))
	}
}

// The terminal's resets that ws's precmd prints. The mode's comes before each prompt. The alternate
// screen's comes after ESC 7, and before the resets once more.
const (
	modeReset   = "\x1b[?2031l"
	screenReset = "\x1b[?25h\x1b7\x1b[?1049l\x1b"
)

// prompts runs the command in zsh -i, and checks that the resets come before each of its two
// prompts, the command's and exit's. The alternate screen's reset comes screens times, and the
// resets once more after each.
func prompts(ctx context.Context, command string, screens int) error {
	input := command + "\nexit 0\n"
	r := e2e.Cmd{Args: []string{"zsh", "-i"}, Stdin: strings.NewReader(input)}.Run(ctx)
	if err := r.Exits(0); err != nil {
		return err
	}
	modes, got := strings.Count(r.Stdout, modeReset), strings.Count(r.Stdout, screenReset)
	if modes != 2+screens || got != screens {
		return fmt.Errorf("zsh -i on %q: %d resets and %d of the alternate screen; want %d and %d",
			command, modes, got, 2+screens, screens)
	}
	return nil
}

// lastLine holds where the file's last line is want, as tail -n 1 prints it.
func lastLine(path, want string) error {
	text, err := read(path)
	if err != nil {
		return err
	}
	text = strings.TrimSuffix(text, "\n")
	return e2e.Equal(text[strings.LastIndex(text, "\n")+1:], want)
}

// power reads power's unit as the user. The display's timer read 10 before setup, so its 0 is the
// unit's.
func (m *mac) power(t *testing.T) {
	r := e2e.Run(t.Context(), "pmset", "-g", "custom")
	e2e.Error(t, r.Exits(0))
	if err := e2e.Equal(acDisplaySleep(r.Stdout), "0"); err != nil {
		e2e.Error(t, fmt.Errorf("pmset -g custom's displaysleep under AC Power: %w", err))
	}
}

func TestAskedFindsZshsQuestions(t *testing.T) {
	t.Parallel()
	if got := asked("a new shell\n"); got != "" {
		t.Errorf("a shell that asks nothing: got %q", got)
	}
	for _, ask := range []string{"zsh compinit: insecure directories, run compaudit for list.",
		"zsh compinit: insecure files, run compaudit for list.",
		"zsh-newuser-install.",
		"You are seeing this message because you have no zsh startup files"} {
		if got := asked("a new shell\n" + ask + "\n"); got != ask {
			t.Errorf("got %q, want %q", got, ask)
		}
	}
}
