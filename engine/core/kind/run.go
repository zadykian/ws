package kind

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
)

// systemPath is the PATH that a run state's commands get, after its spec's path.
const systemPath = account.SystemPath

// pathEnv is the run's PATH: its spec's directories, then the system's.
func (r runAs) pathEnv() string {
	if len(r.s.Path) == 0 {
		return systemPath
	}
	return "PATH=" + strings.Join(r.s.Path, ":") + ":" + strings.TrimPrefix(systemPath, "PATH=")
}

// unset returns env's options that drop the hidden names from the env of line, or none where line
// runs ws, which reads its values from the run's env. env takes its options before any NAME=VALUE.
func (r runAs) unset(line []string) []string {
	if line[0] == r.ws {
		return nil
	}
	var opts []string
	for _, name := range r.hidden {
		opts = append(opts, "-u", name)
	}
	return opts
}

// handTo returns m, or where program is ws's own, the machine that hands it the hidden names. ws
// reads the run's inputs from them, and the machine drops them from every other command.
func handTo(m effect.Machine, ws string, hidden []string, program string) effect.Machine {
	if ws == "" || program != ws || len(hidden) == 0 {
		return m
	}
	return m.Hand(hidden)
}

// runCommand is the run of a run state's command.
type runCommand struct{ r runAs }

func (c runCommand) String() string {
	return "run " + strings.Join(c.r.s.Command, " ") + " as " + c.r.s.User
}

func (c runCommand) Apply(ctx context.Context) error {
	_, err := c.r.exec(ctx, true, c.r.s.Command)
	return err
}

// exec runs a command line as root, with its PATH (pathEnv). With pass set, it passes the output
// to ws's standard error, and otherwise returns it, for a check's prints. Linux
// calls the machine in ws's own env, which unset trims of the hidden names. It drops the caller's
// session too: no run reads root's session, and dotnet fails on a missing runtime directory. macOS
// has no systemd and no such session (macExec).
func (r runAs) exec(ctx context.Context, pass bool, line []string) ([]byte, error) {
	if r.sys == MacOS {
		return r.macExec(ctx, pass, line)
	}
	session := []string{"-u", "XDG_RUNTIME_DIR", "-u", "DBUS_SESSION_BUS_ADDRESS"}
	argv := slices.Concat([]string{"HOME=/root", "env"}, r.unset(line), session, []string{r.pathEnv()}, line)
	m := handTo(r.m, r.ws, r.hidden, line[0])
	if pass {
		return nil, m.Pass(ctx, false, "env", argv...)
	}
	return m.Run(ctx, "env", argv...)
}

// macExec runs a command line on the Mac, where ws runs as the user and sudo alone switches. A
// check, run with pass unset, runs as ws's own user, as a read must ask no password. A check of
// root's paths reads what the Mac keeps readable by all. A command runs as ws's user with no sudo,
// as root through sudo, or as another user through root's sudo.
func (r runAs) macExec(ctx context.Context, pass bool, line []string) ([]byte, error) {
	argv := slices.Concat([]string{"env"}, r.unset(line), []string{r.pathEnv()}, line)
	root := false
	switch {
	case !pass || r.s.User == r.self:
	case r.s.User == "root":
		root = true
	default:
		argv, root = slices.Concat([]string{"sudo", "-u", r.s.User, "-H"}, argv), true
	}
	m := handTo(r.m, r.ws, r.hidden, line[0])
	if pass {
		return nil, m.Pass(ctx, root, argv[0], argv[1:]...)
	}
	return m.Run(ctx, argv[0], argv[1:]...)
}

// Plan plans the command where a path of Creates is missing, or where Check fails, or prints other
// than Prints. A check that cannot run fails too, and the command runs: the check's command is the
// run's to make work.
func (r runAs) Plan(ctx context.Context) ([]resource.Change, error) {
	for _, p := range r.s.Creates {
		_, err := r.m.Stat(p)
		if errors.Is(err, fs.ErrNotExist) {
			return []resource.Change{runCommand{r}}, nil
		}
		if err != nil {
			return nil, err
		}
	}
	if len(r.s.Check) == 0 {
		return nil, nil
	}
	out, err := r.exec(ctx, false, r.s.Check)
	if r.s.Prints != "" && strings.TrimSpace(string(out)) == r.s.Prints {
		return nil, nil
	}
	if r.s.Prints != "" || err != nil {
		return []resource.Change{runCommand{r}}, nil //nolint:nilerr // a failed check is the run to do
	}
	return nil, nil
}
