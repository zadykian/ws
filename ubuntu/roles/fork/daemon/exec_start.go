package daemon

import (
	"context"
	"fmt"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// ready starts a stopped fork, within WS_FORKS running, and records dir.
func (s *Service) ready(c *Call, name, dir string) error {
	unlock := s.forkLocks.Lock(name)
	defer unlock()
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
	n, _, err := s.liveNode(ctx, name)
	if err != nil {
		return err
	}
	if err := s.inFlight.unborn(n); err != nil {
		return err
	}
	if n.Status == "Running" {
		return nil
	}
	if err := s.takeStart(ctx, name); err != nil {
		return err
	}
	note(fmt.Sprintf("fork: starting %s", name))
	err = s.Start(ctx, nodeFork(n))
	s.giveStart(name)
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
	if removing, _ := s.inFlight.held(); removing[name] {
		return Node{}, nil, fail("busy", wire.ExitTempFail, "%s is being removed", name)
	}
	return n, tree, nil
}

// takeStart counts the start of the fork against WS_FORKS running, with the forks that run and the
// creates and starts in flight. A start that ended runs a fork that an older tree shows stopped, so
// a tree read before one ended is read again, as take does.
func (s *Service) takeStart(ctx context.Context, name string) error {
	c := &s.inFlight
	for range staleTries {
		done := c.ended()
		tree, err := s.reader.Tree(ctx)
		if err != nil {
			return err
		}
		if counted, err := c.startWith(tree, done, s.Limits().Running, name); counted {
			return err
		}
	}
	return fail("running", wire.ExitTempFail, "the forks changed while a start counted them: try again")
}

// startWith is one try of takeStart, over a tree read once done creates, removals and starts had
// ended. It counts nothing where the tree is stale.
func (c *inFlight) startWith(tree *Tree, done, limit int, name string) (counted bool, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.done != done {
		return false, nil
	}
	if err := c.roomToRun(tree, limit); err != nil {
		return true, err
	}
	if c.starting == nil {
		c.starting = map[string]bool{}
	}
	c.starting[name] = true
	return true, nil
}

// roomToRun refuses where the forks that run, and the creates and starts in flight, reach WS_FORKS
// running. A fork whose start is in flight counts once, as Incus lists it Running before the start
// ends. Its caller holds c.mu.
func (c *inFlight) roomToRun(tree *Tree, limit int) error {
	if n := c.runningForks(tree) + c.pending + len(c.starting); n >= limit {
		return fail("running", wire.ExitTempFail, "%d forks run or are being made, and WS_FORKS running is %d: stop one first", n, limit)
	}
	return nil
}

// giveStart returns what takeStart took for the fork, and counts the start as ended.
func (s *Service) giveStart(name string) {
	s.inFlight.mu.Lock()
	defer s.inFlight.mu.Unlock()
	delete(s.inFlight.starting, name)
	s.inFlight.done++
}

// runningForks counts the forks that the tree lists Running and that no start in flight counts.
// Its caller holds c.mu.
func (c *inFlight) runningForks(tree *Tree) int {
	running := 0
	for _, name := range tree.Forks() {
		if n, _ := tree.Node(name); n.Status == "Running" && !c.starting[name] {
			running++
		}
	}
	return running
}
