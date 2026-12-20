package guest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// bashrc is ws's bashrc, which root's ~/.bashrc reads.
const bashrc = "/etc/ws/bashrc"

// shell checks the shell role: ble.sh's cache, its line in ~/.bashrc, starship's prompt, atuin's
// history, and the keys.
func shell(t *testing.T) {
	t.Helper()
	e2e.Script(t, "the shell's line, prompt and keys hold", func(t *testing.T) {
		bleCache(t)
		bashrcLink(t)
		prompt(t)
		keys(t)
	})
}

// attachRC is the rcfile of an interactive bash that reads ws's bashrc, attaches ble.sh at once and
// exits.
const attachRC = `. /etc/ws/bashrc
ble-attach
exit
`

// built matches a line that ble.sh prints as it builds a part of its cache.
var built = regexp.MustCompile(`ble[^ ]*: (updating|generating) [^\r\n]*`)

// bleCache checks that a shell on Rex's TERM finds ble.sh's cache built by the setup, as two shells
// that build it at once break each other's. It runs before the keys' shell, which would build what
// the setup left out.
func bleCache(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	rc := filepath.Join(dir, "rc")
	halt(t, os.WriteFile(rc, []byte(attachRC), 0o644)) //nolint:gosec // the case's own rcfile
	e2e.Check(t, "a shell on Rex's TERM finds ble.sh's cache built", func(ctx context.Context) error {
		r := e2e.Run(ctx, "env", "-i", "HOME=/root", "USER=root", "LANG=C.UTF-8", "TERM=xterm-rex",
			"PATH=/usr/local/bin:/usr/bin:/bin", "script", "-qec", "bash --rcfile "+rc+" -i", "/dev/null")
		if err := r.Exits(0); err != nil {
			return err
		}
		if lines := built.FindAllString(r.Stdout, -1); lines != nil {
			return fmt.Errorf("the shell built ble.sh's cache: %q", lines)
		}
		return nil
	})
}

// bashrcLink checks that the shell's line refuses a link at ~/.bashrc. A dry run is enough, as the
// refusal is in the plan.
func bashrcLink(t *testing.T) {
	t.Helper()
	halt(t, os.Rename("/root/.bashrc", "/root/.bashrc.orig"))
	halt(t, os.Symlink("/etc/hostname", "/root/.bashrc"))
	e2e.Check(t, "a link at ~/.bashrc is refused", func(ctx context.Context) error {
		// ws unit picks its side by the directory mise runs in, so the call runs in the guest's.
		r := e2e.Cmd{Args: []string{ws, "unit", "write", "--dry-run", "file/shell-bashrc-line"},
			Dir: "/opt/ws/ubuntu/guest", Show: io.Discard}.Run(ctx)
		switch {
		case r.Code == 0:
			return errors.New("ws unit write planned through a link at ~/.bashrc")
		case r.Code < 0:
			return r.Exits(1)
		case !strings.Contains(r.Stdout, "is a link to /etc/hostname"):
			return fmt.Errorf("ws unit write's refusal names no link to /etc/hostname:\n%s", r.Stdout)
		}
		return nil
	})
	halt(t, os.Remove("/root/.bashrc"))
	halt(t, os.Rename("/root/.bashrc.orig", "/root/.bashrc"))
}

// prompt checks starship's and atuin's configs, where ws's bashrc names them, and the versions that
// their links name. atuin's database sits on the history volume, which the guest mounts.
func prompt(t *testing.T) {
	t.Helper()
	body, err := os.ReadFile(bashrc)
	halt(t, err)
	config := exported(string(body), regexp.MustCompile(`^export STARSHIP_CONFIG=(.*)$`))
	e2e.Check(t, "ws's bashrc names starship's config, which ws wrote", isFile(config))
	// starship warns of a key it does not know on stderr and still exits 0, so the case fails on any
	// warning.
	e2e.Check(t, "starship reads ws's config with no warning", func(ctx context.Context) error {
		r := e2e.Run(ctx, "env", "STARSHIP_CONFIG="+config, "/usr/local/bin/starship", "print-config")
		if err := r.Exits(0); err != nil {
			return err
		}
		if warnings := strings.TrimRight(r.Stderr, "\n"); warnings != "" {
			return fmt.Errorf("starship print-config warned:\n%s", warnings)
		}
		return nil
	})
	e2e.Check(t, "starship runs the version that its link names", linked("/usr/local/bin/starship",
		regexp.MustCompile(`^starship (.*)$`), "/root/.local/share/mise/installs/github-starship-starship/%s/starship"))
	atuin := exported(string(body), regexp.MustCompile(`^export ATUIN_CONFIG_DIR=([^ ]*) `))
	e2e.Check(t, "ws's bashrc names atuin's config, which ws wrote", isFile(atuin+"/config.toml"))
	e2e.Check(t, "the history volume is mounted", ran("mountpoint", "-q", "/var/lib/ws/history"))
	e2e.Check(t, "atuin runs the version that its link names", linked("/usr/local/bin/atuin",
		regexp.MustCompile(`^atuin ([^ ]*)`), "/root/.local/share/mise/installs/github-atuinsh-atuin/%s/atuin"))
}

// exported gives the value that re takes from each line of the text that it matches, a line each,
// as sed -n s/RE/\1/p prints them.
func exported(text string, re *regexp.Regexp) string {
	var found []string
	for line := range strings.Lines(text) {
		if m := re.FindStringSubmatch(strings.TrimSuffix(line, "\n")); m != nil {
			found = append(found, m[1])
		}
	}
	return strings.Join(found, "\n")
}

// isFile is a case whose path is a file, past a link, as test -f wants.
func isFile(path string) func(context.Context) error {
	return func(context.Context) error {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is no file", path)
		}
		return nil
	}
}

// linked is a case whose program's link leads to the path that installs names, of the version
// that re takes from the first line of its --version.
func linked(program string, re *regexp.Regexp, installs string) func(context.Context) error {
	return func(ctx context.Context) error {
		out, err := text(ctx, program, "--version")
		if err != nil {
			return err
		}
		first, _, _ := strings.Cut(out, "\n")
		version := ""
		if m := re.FindStringSubmatch(first); m != nil {
			version = m[1]
		}
		link, err := os.Readlink(program)
		if err != nil {
			return err
		}
		if err := e2e.Equal(link, fmt.Sprintf(installs, version)); err != nil {
			return fmt.Errorf("%s's link: %w", program, err)
		}
		return nil
	}
}

// keysRC is the rcfile of the keys' interactive bash, in the dir %[1]s. It reads ws's bashrc, and
// prints to the dir's file out before ble.sh attaches at the first prompt.
const keysRC = `. /etc/ws/bashrc
ble-bind -m emacs -P >"%[1]s/out"
cd "%[1]s/repo"
echo "z=$(type -t z)" >>"%[1]s/out"
complete -p vim >>"%[1]s/out"
echo "files=$(eval "$FZF_CTRL_T_COMMAND" | sort | paste -sd ,)" >>"%[1]s/out"
echo "dirs=$(eval "$FZF_ALT_C_COMMAND" | sort | paste -sd ,)" >>"%[1]s/out"
exit
`

// keys checks fzf's keys and completion, zoxide's z and atuin's Ctrl+R, in an interactive bash
// under a pty, as ble.sh loads in no other. Ctrl+T and Alt+C list by fd, which skips what git
// ignores, and .git. atuin binds Ctrl+R as a macro of a key that runs its widget, and leaves Up to
// ble.sh.
func keys(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	dir, err := os.MkdirTemp("", "ws-keys.")
	halt(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	repo := filepath.Join(dir, "repo")
	for _, sub := range []string{"", "sub", "gone"} {
		halt(t, os.Mkdir(filepath.Join(repo, sub), 0o750))
	}
	halt(t, e2e.Run(ctx, "git", "-C", repo, "init", "-q").Exits(0))
	for name, body := range map[string]string{".gitignore": "ignored\ngone/\n", "kept": "", "ignored": ""} {
		halt(t, os.WriteFile(filepath.Join(repo, name), []byte(body), 0o644)) //nolint:gosec // a file of the case's own repository
	}
	halt(t, os.WriteFile(filepath.Join(dir, "rc"), []byte(fmt.Sprintf(keysRC, dir)), 0o644)) //nolint:gosec // the case's own rcfile
	// script prints the session, which the case drops. The harness's bound of a minute is the shell's
	// timeout 60.
	e2e.Must(t, "an interactive bash reads ws's bashrc under a pty", ran("env", "-i", "HOME=/root", "USER=root",
		"LANG=C.UTF-8", "TERM=xterm", "PATH=/usr/local/bin:/usr/bin:/bin",
		"script", "-qec", "bash --rcfile "+dir+"/rc -i", "/dev/null"))
	out := filepath.Join(dir, "out")
	for _, c := range []struct{ name, line string }{
		{"Ctrl+T pastes a path that fzf picks", regexp.QuoteMeta("ble-bind -m 'emacs' -x 'C-t' 'fzf-file-widget'")},
		{"Alt+C enters a directory that fzf picks", `ble-bind -m 'emacs' -c 'M-c' '.*"__fzf_cd__"'`},
		{"** then Tab completes a path that fzf picks", `complete .*-F _fzf_path_completion vim`},
		{"z is zoxide's", `z=function`},
		{"Ctrl+R searches atuin's history", `ble-bind -m 'emacs' -s 'C-r' .*`},
		{"atuin's widget runs from its key", `ble-bind -m 'emacs' -x .* '__atuin_widget_run 0'`},
		{"Up stays ble.sh's walk of bash's history", regexp.QuoteMeta("ble-bind -m 'emacs' -f 'up' 'backward-line history'")},
		{"fzf's files are fd's, less what git ignores", `files=.gitignore,kept`},
		{"fzf's directories are fd's, less what git ignores", `dirs=sub/`},
	} {
		e2e.Check(t, c.name, lineIn(out, regexp.MustCompile("^"+c.line+"$")))
	}
}

// lineIn is a case whose file holds a line that re matches whole, as grep -x does.
func lineIn(file string, re *regexp.Regexp) func(context.Context) error {
	return func(context.Context) error {
		body, err := os.ReadFile(file) //nolint:gosec // the file of the case's own bash
		if err != nil {
			return err
		}
		for line := range strings.Lines(string(body)) {
			if re.MatchString(strings.TrimSuffix(line, "\n")) {
				return nil
			}
		}
		return fmt.Errorf("%s holds no line that matches %s:\n%s", file, re, body)
	}
}
