package local

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
)

// killGrace bounds a command's end past its context. A command with a child, such as sudo, has
// this long to end it after SIGTERM, which a kill of the parent would cut short.
const killGrace = 3 * time.Second

// OSMachine is the Machine of the machine that ws runs on.
type OSMachine struct {
	// Sudo is the command that runs another as root. Nil means sudo; empty, for root itself, runs
	// it bare.
	Sudo []string
	// Owner is the uid:gid that root files get. Empty means 0:0; tests set their own.
	Owner string
	// Stderr takes what RunShown, PassInput and Pass pass on. Nil means os.Stderr.
	Stderr io.Writer
	// ReadAdvice is what a side's user does about a root path that ws's user may not read, and ends
	// the error of that read. A read never goes through sudo, so that it asks no password.
	ReadAdvice string
	// Hidden names the variables of ws's env that no command gets in its own env, as they may hold
	// a secret's value. A command, or code it fetched, may log its env or pass it on. As root, it
	// may still read ws's env in /proc. Hand gives them to a command of ws's own.
	Hidden []string
	// handed names the variables of Hidden that this machine's commands keep (Hand).
	handed []string
}

func (m OSMachine) stderr() io.Writer {
	if m.Stderr == nil {
		return os.Stderr
	}
	return m.Stderr
}

func (m OSMachine) sudo() []string {
	if m.Sudo == nil {
		return []string{"sudo", "--"}
	}
	return m.Sudo
}

// ReadFile reads the file.
func (OSMachine) ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path) //nolint:gosec // the path is a step's own, not input
}

// WriteFile writes the file, and sets its mode where it already existed.
func (m OSMachine) WriteFile(path string, data []byte, perm fs.FileMode) error {
	if err := os.WriteFile(path, data, perm); err != nil {
		return err
	}
	return os.Chmod(path, perm)
}

// Run runs the command and returns its standard output.
func (m OSMachine) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return output(m.command(ctx, append([]string{name}, args...)))
}

// RunGroup runs the command as the leader of a new process group, and returns its standard output.
// ctx's end sends the group SIGTERM. A process that left the group may hold the output, and
// WaitDelay bounds that wait.
func (m OSMachine) RunGroup(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := m.command(ctx, append([]string{name}, args...))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = killGrace
	return output(cmd)
}

// RunInput runs the command with stdin as its standard input and returns its standard output.
func (m OSMachine) RunInput(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	cmd := m.command(ctx, append([]string{name}, args...))
	cmd.Stdin = bytes.NewReader(stdin)
	return output(cmd)
}

// RunRoot runs the command through sudo.
func (m OSMachine) RunRoot(ctx context.Context, name string, args ...string) ([]byte, error) {
	return output(m.command(ctx, append(append(m.sudo(), name), args...)))
}

// RunRootInput runs the command through sudo with stdin as its standard input.
func (m OSMachine) RunRootInput(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	cmd := m.command(ctx, append(append(m.sudo(), name), args...))
	cmd.Stdin = bytes.NewReader(stdin)
	return output(cmd)
}

// RunShown runs the command and returns its standard output. Its standard error goes to Stderr.
func (m OSMachine) RunShown(ctx context.Context, root bool, name string, args ...string) ([]byte, error) {
	cmd := m.command(ctx, m.argv(root, name, args))
	cmd.Stderr = m.stderr()
	return output(cmd)
}

// PassInput runs the command with stdin as its standard input, and its standard output and error
// sent to Stderr.
func (m OSMachine) PassInput(ctx context.Context, stdin []byte, name string, args ...string) error {
	cmd := m.command(ctx, append([]string{name}, args...))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(stdin), m.stderr(), m.stderr()
	return finished(cmd, cmd.Run())
}

// Pass runs the command with its standard output and error sent to Stderr, and ws's own
// standard input, where sudo can ask for a password.
func (m OSMachine) Pass(ctx context.Context, root bool, name string, args ...string) error {
	cmd := m.command(ctx, m.argv(root, name, args))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, m.stderr(), m.stderr()
	return finished(cmd, cmd.Run())
}

// Exec replaces ws with the command, found on PATH, with ws's environment less the hidden names,
// and env's entries set.
func (m OSMachine) Exec(name string, args, env []string) error {
	path, err := exec.LookPath(name)
	if err != nil {
		return err
	}
	return syscall.Exec(path, append([]string{name}, args...), m.execEnv(env)) //nolint:gosec // the steps name the command
}

// withEnv returns base with each KEY=VALUE entry of set added, replacing the entry of its name.
func withEnv(base, set []string) []string {
	name := func(e string) string { k, _, _ := strings.Cut(e, "="); return k }
	replaced := map[string]bool{}
	for _, e := range set {
		replaced[name(e)] = true
	}
	out := make([]string, 0, len(base)+len(set))
	for _, e := range base {
		if !replaced[name(e)] {
			out = append(out, e)
		}
	}
	return append(out, set...)
}

func (m OSMachine) argv(root bool, name string, args []string) []string {
	if root {
		return append(append(m.sudo(), name), args...)
	}
	return append([]string{name}, args...)
}

// repoVars name a repository to git, as git rev-parse --local-env-vars lists them. A git before
// 2.40 lists GIT_INTERNAL_SUPER_PREFIX too. A hook or a rebase's exec exports GIT_DIR, which sends
// a command's git to the caller's repository. There, an init makes it again, and a checkout moves
// its HEAD and replaces its index. ws's commands act on the paths that they name, so none gets
// these.
var repoVars = []string{"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_CONFIG", "GIT_CONFIG_PARAMETERS",
	"GIT_CONFIG_COUNT", "GIT_OBJECT_DIRECTORY", "GIT_DIR", "GIT_WORK_TREE", "GIT_IMPLICIT_WORK_TREE",
	"GIT_GRAFT_FILE", "GIT_INDEX_FILE", "GIT_NO_REPLACE_OBJECTS", "GIT_REPLACE_REF_BASE", "GIT_PREFIX",
	"GIT_INTERNAL_SUPER_PREFIX", "GIT_SHALLOW_FILE", "GIT_COMMON_DIR"}

// environ is ws's environment less repoVars and the names that the machine hides.
func (m OSMachine) environ() []string {
	return slices.DeleteFunc(m.unhidden(os.Environ()), func(e string) bool {
		name, _, _ := strings.Cut(e, "=")
		return slices.Contains(repoVars, name)
	})
}

func (m OSMachine) command(ctx context.Context, argv []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // the steps name the command
	cmd.Env = m.environ()
	return cmd
}

func output(cmd *exec.Cmd) ([]byte, error) {
	out, err := cmd.Output()
	return out, finished(cmd, err)
}

// finished is the error of cmd, past what Run or Output returned. ErrWaitDelay is none: the command
// passed, and left a process that holds its output, which a plain run's file never waits on.
func finished(cmd *exec.Cmd, err error) error {
	if err == nil || errors.Is(err, exec.ErrWaitDelay) {
		return nil
	}
	return commandError(cmd, err)
}

func commandError(cmd *exec.Cmd, err error) error {
	var ee *exec.ExitError
	if errors.As(err, &ee) && len(ee.Stderr) > 0 {
		return fmt.Errorf("%v: %w: %s", cmd.Args, err, bytes.TrimSpace(ee.Stderr))
	}
	return fmt.Errorf("%v: %w", cmd.Args, err)
}

// Stat describes the path. A link whose target it cannot stat has a Link and no Mode, whatever the
// error. A guard that looks for links must see one that points into a directory it cannot search.
func (OSMachine) Stat(path string) (effect.Info, error) {
	var info effect.Info
	if l, err := os.Readlink(path); err == nil {
		info.Link = l
	}
	fi, err := os.Stat(path)
	if err != nil {
		if info.Link != "" {
			return info, nil
		}
		return effect.Info{}, err
	}
	info.Mode = fi.Mode()
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		info.UID, info.GID = int(st.Uid), int(st.Gid)
	}
	return info, nil
}

// ReadDir returns the names in the directory, sorted.
func (OSMachine) ReadDir(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names, nil
}

// Mkdir makes the directory with exactly perm, whatever the umask, through sudo where ws runs as
// a user that may not write the parent.
func (m OSMachine) Mkdir(path string, perm fs.FileMode) error {
	if m.asRoot(path) && unwritable(filepath.Dir(path)) {
		return m.sudoMkdir(path, perm)
	}
	if err := os.Mkdir(path, perm); err != nil {
		return err
	}
	return m.Chmod(path, perm)
}
