package daemon

import (
	"context"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// startOpBound bounds a start: incus start, the boot and cloud-init, and the parts' hooks.
const startOpBound = 30 * time.Minute

// startOp is start: a fork below the caller, within WS_FORKS running, which returns once its boot
// is over. A fork that runs is left alone.
func startOp() Operation {
	return Handle(wire.OpStart, OnSubtree, func(a *wire.StartRequest) []*string { return []*string{&a.Name} },
		func(c *Call, args wire.StartRequest) (any, error) {
			ctx, cancel := context.WithTimeout(c.Ctx, startOpBound)
			defer cancel()
			return c.Svc.StartFork(ctx, c.Note, args.Name)
		})
}

// StartFork starts the fork where stopped, under its lock, and returns it as list shows it.
func (s *Service) StartFork(ctx context.Context, note func(string), name string) (wire.Entry, error) {
	lock := s.execs.forkLock(name)
	lock.Lock()
	defer lock.Unlock()
	if err := s.startHeld(ctx, note, name); err != nil {
		return wire.Entry{}, err
	}
	return s.entryNow(ctx, name)
}

// entryNow returns the fork as list shows it, by a fresh read of the tree.
func (s *Service) entryNow(ctx context.Context, name string) (wire.Entry, error) {
	s.reader.Invalidate()
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		return wire.Entry{}, err
	}
	if _, ok := tree.Node(name); !ok {
		return wire.Entry{}, errNotFound
	}
	return entryOf(tree, name), nil
}
