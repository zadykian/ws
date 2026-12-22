package host

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// The files of ws's zsh on the host. root's ~/.zshrc sources the zshrc of every side, which sources
// the host's side first, and ~/.zprofile and ~/.profile read ws's PATH.
const (
	zshrc      = "/etc/ws/zshrc"
	zshSide    = "/etc/ws/zshrc.side"
	zshProfile = "/etc/ws/profile"
	// atuinDB is atuin's own path in root's new home, as the host's side names none. atuin 18.28
	// keeps to ~/.local/share/atuin where it exists, and the runner's root has none.
	atuinDB = "/root/.atuin/data/history.db"
)

// asRoot is the start of a command that runs as a person's root would, with only a home and the
// system's PATH.
var asRoot = []string{"env", "-i", "HOME=/root", "USER=root", "LANG=C.UTF-8", "PATH=/usr/local/bin:/usr/bin:/bin"}

// zsh checks the shell role on the host: the zsh files, root's lines and login shell, and the
// plugins. Then starship's prompt, atuin's history in its own database, and the keys.
func zsh(t *testing.T) {
	t.Helper()
	e2e.Script(t, "the host's zsh, prompt, history and keys hold", func(t *testing.T) {
		zshFiles(t)
		zshPrompt(t)
		e2e.Check(t, "zsh's history is the session's, with no file", zshSession)
		e2e.Check(t, "atuin keeps the host's history in its own database, less a token's shape", atuinLocal)
		zshKeys(t)
	})
}

// zshFiles checks ws's zsh files against the tree's, root's lines in its own, its login shell, and
// the plugins at their pins. A login zsh that is interactive prints nothing of its own.
func zshFiles(t *testing.T) {
	t.Helper()
	for path, ours := range map[string]string{
		zshrc:      "/opt/ws/internal/shellcfg/zshrc",
		zshSide:    "/opt/ws/ubuntu/roles/shell/files/host.zshrc.side",
		zshProfile: "/opt/ws/ubuntu/roles/shell/files/profile",
	} {
		e2e.Check(t, path+" is the tree's", sameFile(path, ours))
	}
	e2e.Check(t, "~/.zshrc ends with the zshrc's line", printing("source /etc/ws/zshrc", "tail", "-n", "1", "/root/.zshrc"))
	e2e.Check(t, "~/.zshenv starts by skipping Ubuntu's compinit",
		printing("skip_global_compinit=1", "head", "-n", "1", "/root/.zshenv"))
	e2e.Check(t, "~/.zprofile starts by reading the profiles as sh",
		printing("emulate sh -c '. /etc/profile; . /etc/ws/profile'", "head", "-n", "1", "/root/.zprofile"))
	e2e.Check(t, "~/.profile starts by reading ws's profile", printing(". /etc/ws/profile", "head", "-n", "1", "/root/.profile"))
	e2e.Check(t, "root's login shell is zsh", printing("/usr/bin/zsh", "sh", "-c", "getent passwd root | cut -d: -f7"))
	for _, plugin := range []string{"zsh-autosuggestions", "zsh-syntax-highlighting"} {
		e2e.Check(t, plugin+" is at its pin", pinned("/root/.local/share/ws/zsh/"+plugin))
	}
	e2e.Check(t, "zsh -lic 'echo ok' prints ok alone", func(ctx context.Context) error {
		r := e2e.Run(ctx, append(slices.Clone(asRoot), "TERM=xterm-256color", "zsh", "-lic", "echo ok")...)
		if err := r.Exits(0); err != nil {
			return err
		}
		if r.Stdout != "ok\n" || r.Stderr != "" {
			return fmt.Errorf("zsh -lic 'echo ok' printed %q, and %q on stderr; want ok alone", r.Stdout, r.Stderr)
		}
		return nil
	})
}

// sameFile is a case whose file holds what the tree's file holds, as cmp -s finds it.
func sameFile(path, want string) func(context.Context) error {
	return func(context.Context) error {
		got, err := os.ReadFile(path) //nolint:gosec // a file of ws's, named by the case
		if err != nil {
			return err
		}
		ours, err := os.ReadFile(want) //nolint:gosec // a file of the tree, named by the case
		if err != nil {
			return err
		}
		if string(got) != string(ours) {
			return fmt.Errorf("%s is not %s", path, want)
		}
		return nil
	}
}

// pinRef matches the commit that a line of mise.host.toml pins a clone at.
var pinRef = regexp.MustCompile(`ref = "([0-9a-f]{40})"`)

// pinned is a case whose clone is at the commit that the shell role's mise.host.toml names for it.
func pinned(clone string) func(context.Context) error {
	return func(ctx context.Context) error {
		spec, err := os.ReadFile("/opt/ws/ubuntu/roles/shell/mise.host.toml")
		if err != nil {
			return err
		}
		var want []string
		for line := range strings.Lines(string(spec)) {
			if m := pinRef.FindStringSubmatch(line); m != nil && strings.Contains(line, `"~`+strings.TrimPrefix(clone, "/root")+`"`) {
				want = append(want, m[1])
			}
		}
		head, err := text(ctx, "git", "-C", clone, "rev-parse", "HEAD")
		if err != nil {
			return err
		}
		if len(want) != 1 || head != want[0] {
			return fmt.Errorf("%s is at %q, not at the commit %q of mise.host.toml", clone, head, want)
		}
		return nil
	}
}

// zshPrompt checks starship's and atuin's configs, where ws's zshrc names them, and the versions
// that their links name.
func zshPrompt(t *testing.T) {
	t.Helper()
	body, err := os.ReadFile(zshrc)
	e2e.Fatal(t, err)
	config := exported(string(body), regexp.MustCompile(`^export STARSHIP_CONFIG=(.*)$`))
	e2e.Check(t, "ws's zshrc names starship's config, which ws wrote", isFile(config))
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
	atuin := exported(string(body), regexp.MustCompile(`^export ATUIN_CONFIG_DIR=(.*)$`))
	e2e.Check(t, "ws's zshrc names atuin's config, which ws wrote", isFile(atuin+"/config.toml"))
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
