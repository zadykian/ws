package daemon

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// termForm is a terminal's name as terminfo spells it, which the exec passes as TERM alone.
var termForm = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)

// loginShell is the command of an exec that names none.
var loginShell = []string{"bash", "-l"}

// maxWord is the longest word of a command that Linux execs: its MAX_ARG_STRLEN, 128 KiB, counts the
// NUL. A request may carry a longer one, which would fail only after Started.
const maxWord = 128<<10 - 1

// execOp is exec: a command in a fork below the caller, which starts first where stopped. The
// command's exit code is the reply's.
func execOp() Operation {
	op := Handle(wire.OpExec, OnSubtree, func(a *wire.ExecRequest) []*string { return []*string{&a.Name} },
		func(c *Call, args wire.ExecRequest) (any, error) {
			if err := checkExec(args); err != nil {
				return nil, err
			}
			leave := c.Svc.execs.enter(args.Name)
			defer leave()
			exit, err := c.Svc.exec(c, args)
			if err != nil {
				return nil, err
			}
			return wire.ExecReply{Exit: exit}, nil
		})
	op.Streams = true
	return op
}

// checkExec refuses a request whose command, directory or terminal cannot reach incus exec whole.
func checkExec(args wire.ExecRequest) error {
	if len(args.Argv) > wire.MaxArgv || slices.ContainsFunc(args.Argv, func(w string) bool { return len(w) > maxWord || strings.ContainsRune(w, 0) }) {
		return fail("bad-request", exitUsage, "the command is not %d words at most, each of %d bytes at most with no NUL", wire.MaxArgv, maxWord)
	}
	if err := checkDir(args.Dir); err != nil {
		return err
	}
	if args.Term != "" && !termForm.MatchString(args.Term) {
		return fail("bad-request", exitUsage, "the terminal's name %q is not terminfo's form", args.Term)
	}
	return nil
}

// exec readies the fork, says Started, and streams the command. It returns the command's exit code.
func (s *Service) exec(c *Call, args wire.ExecRequest) (int, error) {
	if err := s.ready(c, args.Name, args.Dir); err != nil {
		return 0, err
	}
	unit, err := scopeUnit()
	if err != nil {
		return 0, err
	}
	streams, ok := s.M.(effect.Streams)
	if !ok {
		return 0, fail("internal", exitSoftware, "the service's machine streams no command")
	}
	if err := c.Send(wire.TypeStarted, nil); err != nil {
		return 0, fail("gone", exitSoftware, "the client closed before the command started")
	}
	ctx, cancel := context.WithCancel(c.Ctx)
	defer cancel()
	p := newPump(c, args, cancel)
	defer p.close()
	exit, err := streams.Stream(ctx, p.spec, "incus", execArgv(args, unit)...)
	if err != nil {
		if c.Ctx.Err() != nil || p.gone() {
			return 0, fail("gone", exitSoftware, "the client closed before the command ended")
		}
		return 0, fmt.Errorf("run the command in %s: %w", args.Name, err)
	}
	return exit, nil
}

// execArgv is incus exec's arguments: the command as root, in the directory, in a scope of its own.
// systemd-run execs the command in the scope, so its exit code is the command's, and the scope holds
// what the command leaves running.
func execArgv(args wire.ExecRequest, unit string) []string {
	dir := cmp.Or(args.Dir, "/root")
	out := []string{"exec", args.Name, "--cwd", dir}
	if args.Term != "" {
		out = append(out, "--env", "TERM="+args.Term)
	}
	if args.TTY {
		out = append(out, "-t")
	} else {
		out = append(out, "-T")
	}
	out = append(out, "--", "systemd-run", "--scope", "--quiet", "--collect", "--expand-environment=no", "--unit="+unit, "--")
	if len(args.Argv) == 0 {
		return append(out, loginShell...)
	}
	return append(out, args.Argv...)
}

// nodeFork is the fork that a node of the tree holds.
func nodeFork(n Node) Fork {
	return Fork{Name: n.Name, ID: n.State.ID, Parent: n.State.Parent, Label: n.State.Label, Born: n.State.Born}
}
