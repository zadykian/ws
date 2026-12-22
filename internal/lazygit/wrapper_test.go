package lazygit_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The title's escapes: the stack's push and pop, and OSC 2.
const (
	push = "\033[22;2t"
	pop  = "\033[23;2t"
)

func osc(title string) string { return "\033]2;" + title + "\007" }

// program is the wrapper's line that names the lazygit it runs, which a test swaps for its stub.
var program = regexp.MustCompile(`(?m)^lazygit=(.*)$`)

// gitIn runs git in dir with no config of the machine's or the user's, and returns its output. Of
// the test's environment it takes PATH alone, as a rebase's exec sets GIT_DIR to the outer one.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...) //nolint:gosec // the test's own git
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// repository makes a repository at dir with one commit on main.
func repository(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "first")
	return dir
}

// wrapped says how run builds the wrapper's surroundings. Its lazygit is the stub's body, which
// replaces the wrapper as lazygit does, and its program a file that the wrapper runs in the stub's
// place. The stub stays open until the output holds shows, where one is given. Its terminal drops
// the test for a terminal, as a test's stdin and stdout are pipes. A stand-in of uname prints its
// system, where one is given.
type wrapped struct {
	dir, lazygit, shows, program, system string
	terminal                             bool
}

// screen keeps the wrapper's output, and writes the file mark once the output holds shows. The
// buffer is a field, as an embedded one would lend its ReadFrom, which passes Write by.
type screen struct {
	buf         bytes.Buffer
	shows, mark string
}

func (s *screen) Write(p []byte) (int, error) {
	n, err := s.buf.Write(p)
	if err == nil && strings.Contains(s.buf.String(), s.shows) {
		err = os.WriteFile(s.mark, nil, 0o600)
	}
	return n, err
}

// lsofOnLinux stands in for macOS's lsof on Linux. Given the wrapper's arguments alone, it prints
// the process's directory from /proc, as lsof's -Fn does.
const lsofOnLinux = `[ "$*" = "-a -p $3 -d cwd -Fn" ] || exit 1
printf 'p%s\nfcwd\nn%s\n' "$3" "$(readlink "/proc/$3/cwd")"
`

// run runs the wrapper in w.dir, with a stub for lazygit that prints its arguments and exits 3. It
// returns the output and the exit status.
func run(t *testing.T, w wrapped) (out string, code int) {
	t.Helper()
	bin := t.TempDir()
	write := func(path, body string) {
		effecttest.WriteProgram(t, path, "#!/bin/sh\n"+body)
	}
	stub, mark := filepath.Join(bin, "lazygit"), filepath.Join(bin, "shown")
	if w.shows != "" {
		w.lazygit += "\nuntil [ -e " + mark + " ]; do sleep 0.05; done"
	}
	write(stub, w.lazygit+"\necho \"lazygit $*\"\nexit 3\n")
	// The ceiling keeps git from finding a repository that holds the test's directories.
	env := []string{"PATH=" + bin + ":/usr/bin:/bin", "HOME=" + bin, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CEILING_DIRECTORIES=" + os.TempDir()}
	if w.program == "" {
		w.program = stub
	}
	if w.system == "Darwin" {
		write(filepath.Join(bin, "uname"), "echo Darwin\n")
		write(filepath.Join(bin, "lsof"), lsofOnLinux)
	}
	script := program.ReplaceAllLiteralString(string(wrapper), "lazygit="+w.program)
	script = strings.ReplaceAll(script, "sleep 1", "sleep 0.1")
	if w.terminal {
		script = strings.ReplaceAll(script, "[ ! -t 0 ] || [ ! -t 1 ]", "false")
	}
	path := filepath.Join(bin, "wrapper")
	write(path, script)
	// The bound ends a stub whose title never shows. The test then prints the output.
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/sh", path, "a", "b c") //nolint:gosec // the test's own script
	cmd.Dir, cmd.Env = w.dir, env
	// The watcher holds the output open until it sees lazygit gone.
	cmd.WaitDelay = 5 * time.Second
	stdout := &screen{shows: w.shows, mark: mark}
	cmd.Stdout, cmd.Stderr = stdout, stdout
	err := cmd.Run()
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("run: %v", err)
	}
	return stdout.buf.String(), ee.ExitCode()
}

// watchers are the systems whose watcher a test can run here, as uname names them, "" for the
// machine's own. On Linux, macOS's runs too, by stand-ins of uname and lsof that read /proc. On a
// Mac, its own lsof runs.
func watchers(t *testing.T) []string {
	t.Helper()
	switch runtime.GOOS {
	case "linux":
		return []string{"", "Darwin"}
	case "darwin":
		return []string{""}
	}
	t.Skip("the watcher reads /proc on Linux and lsof on macOS")
	return nil
}

func TestTheWrapperPassesAPipeThrough(t *testing.T) {
	t.Parallel()
	out, code := run(t, wrapped{dir: t.TempDir()})
	if out != "lazygit a b c\n" || code != 3 {
		t.Errorf("out %q, exit %d", out, code)
	}
}

func TestTheWrapperNamesTheRepositoryAndBranch(t *testing.T) {
	t.Parallel()
	dir := repository(t, filepath.Join(t.TempDir(), "ws"))
	out, code := run(t, wrapped{dir: dir, terminal: true})
	if want := push + osc("ws: main") + "lazygit a b c\n" + pop; out != want {
		t.Errorf("out %q, want %q", out, want)
	}
	if code != 3 {
		t.Errorf("exit %d, want lazygit's", code)
	}
}

func TestTheWrapperFollowsACheckout(t *testing.T) {
	t.Parallel()
	title := osc("ws: feat/x")
	for _, system := range watchers(t) {
		dir := repository(t, filepath.Join(t.TempDir(), "ws"))
		gitIn(t, dir, "branch", "feat/x")
		out, _ := run(t, wrapped{dir: dir, terminal: true, system: system, lazygit: "git switch -q feat/x", shows: title})
		if want := push + osc("ws: main") + title + "lazygit a b c\n" + pop; out != want {
			t.Errorf("%q: out %q, want %q", system, out, want)
		}
	}
}

func TestTheWrapperFollowsAnotherRepository(t *testing.T) {
	t.Parallel()
	title := osc("ikeward: main")
	for _, system := range watchers(t) {
		root := t.TempDir()
		dir := repository(t, filepath.Join(root, "ws"))
		other := repository(t, filepath.Join(root, "ikeward"))
		out, _ := run(t, wrapped{dir: dir, terminal: true, system: system, lazygit: "cd " + other, shows: title})
		if want := push + osc("ws: main") + title + "lazygit a b c\n" + pop; out != want {
			t.Errorf("%q: out %q, want %q", system, out, want)
		}
	}
}

// A lazygit of another user's is refused before it runs, so that root runs no file of the user's
// on the Mac. A test as root gives its program to nobody, and another test takes one of root's.
func TestTheWrapperRefusesAnotherUsersLazygit(t *testing.T) {
	t.Parallel()
	program := "/bin/sh"
	if os.Geteuid() == 0 {
		program = filepath.Join(t.TempDir(), "lazygit")
		effecttest.WriteProgram(t, program, "#!/bin/sh\necho ran\n")
		if err := os.Chown(program, 65534, 65534); err != nil {
			t.Fatal(err)
		}
	}
	out, code := run(t, wrapped{dir: t.TempDir(), program: program})
	if want := "lazygit: " + program + " is another user's: run lazygit as that user\n"; out != want || code != 1 {
		t.Errorf("out %q, exit %d; want %q, 1", out, code, want)
	}
}

func TestTheWrapperNamesALinkedWorktreeByItsMainTree(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := repository(t, filepath.Join(root, "ws"))
	tree := filepath.Join(root, "ws", ".claude", "worktrees", "fix")
	gitIn(t, dir, "worktree", "add", "-q", "-b", "fix/1", tree)
	out, _ := run(t, wrapped{dir: tree, terminal: true})
	if !strings.Contains(out, osc("ws: fix/1")) {
		t.Errorf("out %q", out)
	}
}

func TestTheWrapperNamesADetachedHeadByItsHash(t *testing.T) {
	t.Parallel()
	dir := repository(t, filepath.Join(t.TempDir(), "ws"))
	gitIn(t, dir, "switch", "-q", "--detach")
	out, _ := run(t, wrapped{dir: dir, terminal: true})
	if want := osc("ws: " + gitIn(t, dir, "rev-parse", "--short", "HEAD")); !strings.Contains(out, want) {
		t.Errorf("out %q, want %q in it", out, want)
	}
}

func TestTheWrapperSetsNoTitleOutsideARepository(t *testing.T) {
	t.Parallel()
	out, code := run(t, wrapped{dir: t.TempDir(), terminal: true})
	if out != push+"lazygit a b c\n"+pop || code != 3 {
		t.Errorf("out %q, exit %d", out, code)
	}
}

func TestTheWrapperDropsControlCharacters(t *testing.T) {
	t.Parallel()
	dir := repository(t, filepath.Join(t.TempDir(), "w\033]0;x\007s"))
	out, _ := run(t, wrapped{dir: dir, terminal: true})
	if want := push + osc("w]0;xs: main") + "lazygit a b c\n" + pop; out != want {
		t.Errorf("out %q, want %q", out, want)
	}
}
