package daemon

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// removeBound bounds the removal of a fork whose exec asked for it, which runs past the client.
const removeBound = 10 * time.Minute

// termForm is a terminal's name as terminfo spells it, which the exec passes as TERM alone.
var termForm = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)

// loginShell is the command of an exec that names none: root's login shell, which the shell role
// sets, in a fork of the guest.
var loginShell = []string{"zsh", "-l"}

// maxWord is the longest word of a command that Linux execs: its MAX_ARG_STRLEN counts the NUL. A
// request may carry a longer one, which would fail only after Started.
const maxWord = 128<<10 - 1

// execOp is exec: a command in a fork below the caller, which starts first where stopped. The
// command's exit code is the reply's, whatever the removal that the request asks. A fork whose
// start was refused or failed stays, as it may hold work, and so does each fork as the service
// stops.
func execOp() Operation {
	op := Handle(wire.OpExec, OnSubtree, func(a *wire.ExecRequest) []*string { return []*string{&a.Name} },
		func(c *Call, args wire.ExecRequest) (any, error) {
			if err := checkExec(args); err != nil {
				return nil, err
			}
			// The idle starts again once the command ends, after the leave: the clock is read then.
			defer func() { c.Svc.idle.touch(args.Name, c.Svc.Now()) }()
			leave := c.Svc.execs.enter(args.Name)
			defer leave()
			if !wire.Jump(args.Argv) {
				defer c.Svc.commands.enter(args.Name)()
			}
			exit, started, err := c.Svc.exec(c, args)
			if args.Remove && started && c.Svc.base.Err() == nil {
				// The client gives its terminal back now, as the removal may take minutes.
				_ = c.Send(wire.TypeEnded, nil)
				c.Svc.removeAfter(c, args.Name)
			}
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
		return fail("bad-request", wire.ExitUsage, "the command is not %d words at most, each of %d bytes at most with no NUL", wire.MaxArgv, maxWord)
	}
	if err := checkDir(args.Dir); err != nil {
		return err
	}
	if args.Term != "" && !termForm.MatchString(args.Term) {
		return fail("bad-request", wire.ExitUsage, "the terminal's name %q is not terminfo's form", args.Term)
	}
	return nil
}

// exec readies the fork, says Started, and streams the command. It returns the command's exit
// code, and whether the fork was readied for it, as a client gone before Started leaves it running.
func (s *Service) exec(c *Call, args wire.ExecRequest) (int, bool, error) {
	if err := s.ready(c, args.Name, args.Dir); err != nil {
		return 0, false, err
	}
	unit, err := scopeUnit()
	if err != nil {
		return 0, true, err
	}
	streams, ok := s.M.(effect.Streams)
	if !ok {
		return 0, true, fail("internal", wire.ExitSoftware, "the service's machine streams no command")
	}
	if err := c.Send(wire.TypeStarted, nil); err != nil {
		return 0, true, fail("gone", wire.ExitSoftware, "the client closed before the command started")
	}
	ctx, cancel := context.WithCancel(c.Ctx)
	defer cancel()
	p := newPump(c, args, cancel)
	defer p.close()
	exit, err := streams.Stream(ctx, p.spec, "incus", execArgv(args, unit)...)
	if err != nil {
		if c.Ctx.Err() != nil || p.gone() {
			return 0, true, fail("gone", wire.ExitSoftware, "the client closed before the command ended")
		}
		return 0, true, fmt.Errorf("run the command in %s: %w", args.Name, err)
	}
	return exit, true, nil
}

// execArgv is incus exec's arguments: the command as root, in the directory, in a scope of its
// own. systemd-run execs the command in the scope, so its exit code is the command's, and the scope
// holds what the command leaves running.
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

// removeAfter removes the fork once its command ended, past the client's end, as fork run --rm
// asks. It holds the fork as fork remove does, so that no create, exec or stop of it runs beside
// it. A removal that fails leaves the command's exit code, and says why on the client's standard
// error.
func (s *Service) removeAfter(c *Call, name string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Ctx), removeBound)
	defer cancel()
	err := s.holdSubtree(ctx, name, func(tree *Tree, names []string) error {
		if kids := tree.Children(name); len(kids) > 0 {
			return fmt.Errorf("it holds forks of its own: %s", strings.Join(kids, ", "))
		}
		// This exec counts as one until it leaves: a second is another client's, as ssh's nc.
		if s.OpenExecs(name) > 1 {
			return errors.New("another command runs in it")
		}
		_, err := s.removeAll(ctx, names)
		return err
	})
	if err != nil && !errors.Is(err, errNotFound) {
		s.Log(fmt.Sprintf("fork: remove %s after its command: %v", name, err))
		c.Note(fmt.Sprintf("fork: %s was not removed: %v", name, err))
	}
}

// nodeFork is the fork that a node of the tree holds, as the hooks take it.
func nodeFork(n Node) Fork {
	f := Fork{Name: n.Name, ID: n.State.ID, Parent: n.State.Parent, Label: n.State.Label, Born: n.State.Born}
	if len(n.State.Dirs) > 0 {
		f.Dir = n.State.Dirs[0]
	}
	return f
}
