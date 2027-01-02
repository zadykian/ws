package daemon

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// removeOpBound bounds a removal: its checks, the starts of the forks that a stop outside left
// unchecked, and the removals of a subtree.
const removeOpBound = 30 * time.Minute

// checkStopBound bounds the stop of a fork that a check started: the tree's read, the guard's check,
// incus stop and the write of the answer.
const checkStopBound = listLimit + guardLimit + stopLimit + editLimit

// removeOp is remove: a fork below the caller, and with Tree its own forks. Unless Force, a fork of
// them that runs a command or holds work refuses the whole call, so that it removes none.
func removeOp() Operation {
	op := Handle(wire.OpRemove, OnSubtree, func(a *wire.RemoveRequest) []*string { return []*string{&a.Name} },
		func(c *Call, args wire.RemoveRequest) (any, error) {
			return c.Svc.RemoveForks(c.Ctx, args)
		})
	op.Within = removeOpBound
	return op
}

// RemoveForks removes the fork and, with Tree, its subtree, deepest first.
func (s *Service) RemoveForks(ctx context.Context, args wire.RemoveRequest) (wire.RemoveReply, error) {
	var reply wire.RemoveReply
	err := s.holdSubtree(ctx, args.Name, func(tree *Tree, names []string) error {
		if kids := tree.Children(args.Name); len(kids) > 0 && !args.Tree {
			return fail("has-forks", wire.ExitGuarded, "%s holds forks of its own: %s. --tree removes them with it", args.Name, strings.Join(kids, ", "))
		}
		if args.Check {
			commands, faults := s.countCommands(ctx, tree, names)
			reply = wire.RemoveReply{Forks: names, Commands: commands, Guarded: s.guarded(ctx, tree, names, faults)}
			return nil
		}
		if !args.Force {
			if err := s.refuse(ctx, tree, names); err != nil {
				return err
			}
		}
		removed, err := s.removeAll(ctx, names)
		if err != nil && len(removed) > 0 {
			// A failure carries no reply, so it names the forks gone, and the journal its cause.
			s.Log("fork: " + err.Error())
			return fail("internal", wire.ExitSoftware, "removed %s, then the service failed: its journal says why", strings.Join(removed, ", "))
		}
		reply.Forks = removed
		return err
	})
	return reply, err
}

// refuse fails where a fork of names runs a command, before the guard's search, which may take
// minutes, and then where one holds work.
func (s *Service) refuse(ctx context.Context, tree *Tree, names []string) error {
	commands, faults := s.countCommands(ctx, tree, names)
	if len(commands) > 0 {
		return fail("busy", wire.ExitRunning, "%s of fork exec or fork run, which the removal ends. --force removes it with its work. "+
			"To keep the check of its work, run ws ubuntu guest fork stop --force first, or on the host ws ubuntu host forks stop --force",
			DescribeCommands(names, commands))
	}
	if work := s.guarded(ctx, tree, names, faults); len(work) > 0 {
		return fail("guarded", wire.ExitGuarded, "%s. --force removes it with its work", DescribeWork(work))
	}
	return nil
}

// countCommands returns the count of each fork of names that runs a command, and the fault of each
// whose count failed.
func (s *Service) countCommands(ctx context.Context, tree *Tree, names []string) (commands map[string]int, faults map[string]string) {
	commands, faults = map[string]int{}, map[string]string{}
	for _, name := range names {
		n, _ := tree.Node(name)
		running, err := s.commandsIn(ctx, n)
		switch {
		case err != nil:
			faults[name] = "the count of its commands: " + err.Error()
		case running > 0:
			commands[name] = running
		}
	}
	return commands, faults
}

// holdSubtree runs act over the fork and its subtree, read again once it holds their locks, as an
// exec may have started one before. Each create of the forks waits, and an exec's start of one
// waits, then finds it gone where act removed it.
func (s *Service) holdSubtree(ctx context.Context, name string, act func(*Tree, []string) error) error {
	names, unlock, err := s.lockSubtree(ctx, name)
	if err != nil {
		return err
	}
	defer unlock()
	for _, n := range names {
		unlockFork := s.forkLocks.Lock(n)
		defer unlockFork()
	}
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		return err
	}
	if _, held := tree.Node(name); !held {
		return errNotFound
	}
	return act(tree, names)
}

// removeAll marks the forks removed, so that no create counts or picks one or returns its label,
// and removes them, the deepest first, as the tree reads now. It returns those removed. A check
// marks none, so that a fork it keeps stays whole to the creates.
func (s *Service) removeAll(ctx context.Context, names []string) ([]string, error) {
	release, err := s.inFlight.hold(names)
	if err != nil {
		return nil, err
	}
	defer release()
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		return nil, err
	}
	removed := []string{}
	for _, name := range slices.Backward(names) {
		n, ok := tree.Node(name)
		if !ok {
			continue
		}
		if err := s.Remove(ctx, nodeFork(n), n.Status == "Running"); err != nil {
			return removed, fmt.Errorf("remove %s: %w", name, err)
		}
		removed = append(removed, name)
	}
	return removed, nil
}

// lockSubtree takes the lock of children of the fork and of each fork below it, from the top
// down. It returns the fork and its subtree level by level, as a tree read under them lists them.
// A fork that a create made before its lock was taken is taken in the next round.
func (s *Service) lockSubtree(ctx context.Context, name string) ([]string, func(), error) {
	var held []func()
	locked := map[string]bool{}
	unlock := func() {
		for _, give := range slices.Backward(held) {
			give()
		}
	}
	for range maxWalk {
		tree, err := s.reader.Tree(ctx)
		if err != nil {
			unlock()
			return nil, nil, err
		}
		names := append([]string{name}, tree.Subtree(name)...)
		fresh := slices.DeleteFunc(slices.Clone(names), func(n string) bool { return locked[n] })
		if len(fresh) == 0 {
			return names, unlock, nil
		}
		for _, n := range fresh {
			held, locked[n] = append(held, s.childLocks.Lock(n)), true
		}
	}
	unlock()
	return nil, nil, fail("busy", wire.ExitTempFail, "the forks below %s kept changing: try again", name)
}

// hold marks the forks as removed, so that no create counts or picks one or returns its label. It
// refuses a fork that another removal holds.
func (c *inFlight) hold(names []string) (release func(), err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if i := slices.IndexFunc(names, func(n string) bool { return c.removing[n] }); i >= 0 {
		return nil, fail("busy", wire.ExitTempFail, "%s is being removed already", names[i])
	}
	if c.removing == nil {
		c.removing = map[string]bool{}
	}
	for _, n := range names {
		c.removing[n] = true
	}
	return func() {
		c.mu.Lock()
		c.done++
		defer c.mu.Unlock()
		for _, n := range names {
			delete(c.removing, n)
		}
	}, nil
}

// guarded returns the forks of names that hold work or that the guard could not check. A stopped
// fork that a stop outside the service left unchecked is started and stopped first, as the stop
// keeps its answer. A fork whose commands did not count, by faults, is unchecked, and asked no more.
func (s *Service) guarded(ctx context.Context, tree *Tree, names []string, faults map[string]string) []wire.Work {
	var out []wire.Work
	for _, name := range names {
		if fault := faults[name]; fault != "" {
			out = append(out, workOf(name, unchecked(s.Now().UTC(), fault)))
			continue
		}
		n, _ := tree.Node(name)
		g := s.guardOf(ctx, n)
		if g.Unchecked && n.Status != "Running" {
			g = s.recheck(ctx, n)
		}
		if !g.Clean {
			out = append(out, workOf(name, g))
		}
	}
	return out
}

// workOf is the work that keeps a fork, as a removal reports it.
func workOf(name string, g Guard) wire.Work {
	return wire.Work{Name: name, Unchecked: g.Unchecked, Fault: g.Fault, Repos: g.Repos}
}

// recheck starts the stopped fork within WS_FORKS running, and stops it, which keeps its answer.
// The removal holds the fork's lock.
func (s *Service) recheck(ctx context.Context, n Node) Guard {
	if err := s.takeStart(ctx, n.Name); err != nil {
		return unchecked(s.Now().UTC(), "it was stopped outside the service, and its start to check it: "+err.Error())
	}
	f := nodeFork(n)
	err := s.Start(ctx, f)
	s.giveStart(n.Name)
	// A start that failed past incus start leaves the fork running, outside WS_FORKS running. The
	// stop outlives the call, as a client that left would leave it running too.
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), checkStopBound)
	defer cancel()
	if stopErr := s.Stop(stopCtx, f); err == nil {
		err = stopErr
	}
	if err != nil {
		return unchecked(s.Now().UTC(), "its start and stop to check it: "+err.Error())
	}
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		return unchecked(s.Now().UTC(), err.Error())
	}
	n, _ = tree.Node(n.Name)
	return kept(n)
}

// DescribeCommands names each fork of names that runs a command, with its count, on one line.
func DescribeCommands(names []string, commands map[string]int) string {
	var forks []string
	for _, name := range names {
		if n := commands[name]; n > 0 {
			forks = append(forks, fmt.Sprintf("%s runs %d commands", name, n))
		}
	}
	return strings.Join(forks, "; ")
}

// DescribeWork names each fork's work on one line, or why the guard could not check it. guests
// remove's question shows it too.
func DescribeWork(work []wire.Work) string {
	var forks []string
	for _, w := range work {
		if w.Unchecked {
			forks = append(forks, fmt.Sprintf("%s is unchecked: %s", w.Name, w.Fault))
			continue
		}
		var repos []string
		for _, r := range w.Repos {
			var what []string
			if r.Commits > 0 {
				what = append(what, fmt.Sprintf("%d commits no remote holds", r.Commits))
			}
			if len(r.Changed) > 0 {
				what = append(what, "changed "+strings.Join(r.Changed, ", "))
			}
			repos = append(repos, r.Path+" ("+strings.Join(what, "; ")+")")
		}
		forks = append(forks, fmt.Sprintf("%s holds work in %s", w.Name, strings.Join(repos, ", ")))
	}
	return strings.Join(forks, "; ")
}
