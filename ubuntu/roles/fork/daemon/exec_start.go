package daemon

import (
	"context"
	"fmt"
	"sync"
)

// forkLock returns the lock of the fork's start and its record, so that two execs start it once and
// lose neither's directory.
func (e *execs) forkLock(fork string) *sync.Mutex {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.locks == nil {
		e.locks = map[string]*sync.Mutex{}
	}
	if e.locks[fork] == nil {
		e.locks[fork] = &sync.Mutex{}
	}
	return e.locks[fork]
}

// ready starts a stopped fork, within WS_FORKS running, and records dir.
func (s *Service) ready(c *Call, name, dir string) error {
	lock := s.execs.forkLock(name)
	lock.Lock()
	defer lock.Unlock()
	if err := s.startHeld(c.Ctx, c.Note, name); err != nil {
		return err
	}
	if err := s.recordDir(c.Ctx, name, dir); err != nil {
		return fmt.Errorf("record the directory of %s: %w", name, err)
	}
	return nil
}

// startHeld starts the fork where stopped, within WS_FORKS running. The caller holds the
// fork's lock.
func (s *Service) startHeld(ctx context.Context, note func(string), name string) error {
	n, tree, err := s.liveNode(ctx, name)
	if err != nil {
		return err
	}
	if n.Status == "Running" {
		return nil
	}
	if err := s.takeStart(tree); err != nil {
		return err
	}
	note(fmt.Sprintf("fork: starting %s", name))
	err = s.Start(ctx, nodeFork(n))
	s.giveStart()
	if err != nil {
		return fmt.Errorf("start %s: %w", name, err)
	}
	return nil
}

// nodeNow reads the tree and returns the fork's node with it, or errNotFound.
func (s *Service) nodeNow(ctx context.Context, name string) (Node, *Tree, error) {
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		return Node{}, nil, err
	}
	n, ok := tree.Node(name)
	if !ok {
		return Node{}, nil, errNotFound
	}
	return n, tree, nil
}

// liveNode is nodeNow for a start or a stop, which refuses a fork that a removal holds.
func (s *Service) liveNode(ctx context.Context, name string) (Node, *Tree, error) {
	n, tree, err := s.nodeNow(ctx, name)
	if err != nil {
		return Node{}, nil, err
	}
	if removing, _ := s.creating.held(); removing[name] {
		return Node{}, nil, fail("busy", exitTempFail, "%s is being removed", name)
	}
	return n, tree, nil
}

// takeStart counts a start against WS_FORKS running, with the forks that run and the creates and
// starts in flight, under the lock of the creates.
func (s *Service) takeStart(tree *Tree) error {
	limits := s.Limits()
	c := &s.creating
	c.mu.Lock()
	defer c.mu.Unlock()
	if n := runningForks(tree) + c.pending + c.starting; n >= limits.Running {
		return fail("running", exitTempFail, "%d forks run or are being made, and WS_FORKS running is %d: stop one first", n, limits.Running)
	}
	c.starting++
	return nil
}

// giveStart returns what takeStart took.
func (s *Service) giveStart() {
	s.creating.mu.Lock()
	defer s.creating.mu.Unlock()
	s.creating.starting--
}

// runningForks counts the forks of the tree that run.
func runningForks(tree *Tree) int {
	running := 0
	for _, name := range tree.Forks() {
		if n, _ := tree.Node(name); n.Status == "Running" {
			running++
		}
	}
	return running
}
