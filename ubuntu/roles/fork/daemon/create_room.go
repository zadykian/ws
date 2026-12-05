package daemon

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/zadykian/ws/ubuntu/handles"
)

// slot is what one create took: its id, and the fork that it removes to make room, if any.
type slot struct {
	id     int
	victim string
}

// take checks the limits against the tree and the creates in flight, and takes an id, all under one
// lock. At the total it picks the oldest fork that it may remove.
func (s *Service) take(ctx context.Context, tree *Tree, caller string) (slot, error) {
	limits := s.Limits()
	c := &s.creating
	c.mu.Lock()
	defer c.mu.Unlock()
	if depth := tree.Depth(caller) + 1; depth > limits.Depth {
		return slot{}, fail("depth", exitNoPerm, "a fork of %s would be %d levels below its guest, past WS_FORKS depth %d", caller, depth, limits.Depth)
	}
	forks := tree.Forks()
	if n := runningForks(tree) + c.pending + c.starting; n >= limits.Running {
		return slot{}, fail("running", exitTempFail, "%d forks run or are being made, and WS_FORKS running is %d: stop one first", n, limits.Running)
	}
	var sl slot
	if total := c.total(forks); total >= limits.Total {
		if sl.victim = s.oldestIdle(ctx, tree, caller); sl.victim == "" {
			return slot{}, fail("total", exitTempFail, "%d forks exist, WS_FORKS total is %d, and none is clean and idle: remove one of yours that is stopped: %s",
				total, limits.Total, stoppedBelow(tree, caller))
		}
		if c.removing == nil {
			c.removing = map[string]bool{}
		}
		c.removing[sl.victim] = true
	}
	if sl.id = freeID(tree, c.ids); sl.id == 0 {
		delete(c.removing, sl.victim)
		return slot{}, fail("no-id", exitTempFail, "no id is left below %d", handles.IDTop)
	}
	if c.ids == nil {
		c.ids = map[int]bool{}
	}
	c.ids[sl.id] = true
	c.pending++
	return sl, nil
}

// give returns what take took.
func (s *Service) give(sl slot) {
	c := &s.creating
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.ids, sl.id)
	delete(c.removing, sl.victim)
	delete(c.names, sl.id)
	c.pending--
}

// named records the name the create of id gives, so that a list showing its fork counts it once.
func (c *creates) named(id int, name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.names == nil {
		c.names = map[int]string{}
	}
	c.names[id] = name
}

// total counts the forks listed that no create removes or makes, and each create in flight. Its
// caller holds c.mu.
func (c *creates) total(forks []string) int {
	making := map[string]bool{}
	for _, name := range c.names {
		making[name] = true
	}
	n := c.pending
	for _, name := range forks {
		if !c.removing[name] && !making[name] {
			n++
		}
	}
	return n
}

// makeRoom removes the fork victim, where a create at the total picked one. It drops the fork from
// the removals in flight once Incus holds it no more, so that no list counts it twice.
func (s *Service) makeRoom(ctx context.Context, tree *Tree, victim string) error {
	if victim == "" {
		return nil
	}
	n, _ := tree.Node(victim)
	f := Fork{Name: victim, ID: n.State.ID, Parent: n.State.Parent, Label: n.State.Label, Born: n.State.Born}
	if err := s.Remove(ctx, f, n.Status == "Running"); err != nil {
		return fmt.Errorf("remove the oldest idle fork %s to make room: %w", victim, err)
	}
	s.Log(fmt.Sprintf("fork: removed %s, the oldest clean and idle fork, as WS_FORKS total was reached", victim))
	s.creating.mu.Lock()
	delete(s.creating.removing, victim)
	s.creating.mu.Unlock()
	return nil
}

// oldestIdle returns the oldest fork that is clean and runs no command, or "" for none. It skips a
// fork that a create removes, one that holds a fork, one whose create is in flight, and the caller
// and those above it.
func (s *Service) oldestIdle(ctx context.Context, tree *Tree, caller string) string {
	above := map[string]bool{}
	for at, i := caller, 0; at != "" && i < maxWalk; i++ {
		above[at] = true
		n, _ := tree.Node(at)
		at = n.State.Parent
	}
	forks := slices.Clone(tree.Forks())
	slices.SortStableFunc(forks, func(a, b string) int {
		na, _ := tree.Node(a)
		nb, _ := tree.Node(b)
		return cmp.Or(na.State.Born.Compare(nb.State.Born), strings.Compare(a, b))
	})
	for _, name := range forks {
		n, _ := tree.Node(name)
		if above[name] || s.creating.removing[name] || len(tree.Children(name)) > 0 || n.State.Born.IsZero() {
			continue
		}
		if s.holds(ctx, s.Clean, n, false) && !s.holds(ctx, s.Busy, n, true) {
			return name
		}
	}
	return ""
}

// holds asks check of the fork, and reads an unset check as false and one that fails as failed, so
// that a fork whose state is unknown is kept.
func (s *Service) holds(ctx context.Context, check func(context.Context, Node) (bool, error), n Node, failed bool) bool {
	if check == nil {
		return false
	}
	ok, err := check(ctx, n)
	if err != nil {
		s.Log(fmt.Sprintf("fork: a check of %s failed: %v", n.Name, err))
		return failed
	}
	return ok
}
