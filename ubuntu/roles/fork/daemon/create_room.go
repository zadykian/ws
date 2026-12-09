package daemon

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// takeTries bounds the picks of a fork to remove at the total: another create may take a pick
// while its checks run, and a pick then goes again.
const takeTries = 3

// slot is what one create took: its id, its parent, and the fork that it removes to make room, if
// any.
type slot struct {
	id     int
	parent string
	victim string
}

// The ends of one try of take.
type tryEnd int

const (
	took  tryEnd = iota // it took a slot, or failed
	full                // the total is reached and it holds no pick
	stale               // a create or a removal ended since the tree's read
)

// take checks the limits against a fresh tree and the creates in flight, and takes an id, under
// the creates' lock. At the total it picks the oldest fork that it may remove, whose checks run
// outside the lock, and tries again with the pick. A try whose tree a create or a removal made
// stale since its read tries again too. It returns the tree that it counted.
func (s *Service) take(ctx context.Context, caller string) (*Tree, slot, error) {
	victim, picked := "", false
	for try := 0; ; try++ {
		done := s.creating.ended()
		tree, err := s.reader.Tree(ctx)
		if err != nil {
			return nil, slot{}, err
		}
		last := try == takeTries-1
		sl, end, err := s.takeWith(tree, caller, victim, last || (picked && victim == ""), done)
		switch {
		case end == took || err != nil:
			return tree, sl, err
		case end == stale && last:
			return nil, slot{}, fail("total", wire.ExitTempFail, "the forks changed while a create counted them: try again")
		case end == full:
			victim, picked = s.oldestIdle(ctx, tree, caller), true
		}
	}
}

// takeWith is one try of take, with victim as the pick, "" for none, over a tree read once done
// creates and removals had ended. At the total with no pick that another create left free, it ends
// full, or refuses where last is set.
func (s *Service) takeWith(tree *Tree, caller, victim string, last bool, done int) (slot, tryEnd, error) {
	limits := s.Limits()
	c := &s.creating
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.done != done {
		return slot{}, stale, nil
	}
	// Another create's pick removes a fork under its start lock alone, not its creates' lock.
	if c.removing[caller] {
		return slot{}, took, fail("busy", wire.ExitTempFail, "%s is being removed", caller)
	}
	if depth := tree.Depth(caller) + 1; depth > limits.Depth {
		return slot{}, took, fail("depth", wire.ExitNoPerm, "a fork of %s would be %d levels below its guest, past WS_FORKS depth %d", caller, depth, limits.Depth)
	}
	if n := runningForks(tree) + c.pending + c.starting; n >= limits.Running {
		return slot{}, took, fail("running", wire.ExitTempFail, "%d forks run or are being made, and WS_FORKS running is %d: stop one first", n, limits.Running)
	}
	sl := slot{parent: caller}
	if n := c.total(tree.Forks()); n >= limits.Total {
		_, held := tree.Node(victim)
		switch {
		// A create from the pick may have ended as its checks ran: its fork keeps the pick.
		case held && !c.removing[victim] && c.sources[victim] == 0 && len(tree.Children(victim)) == 0:
			sl.victim = victim
		case !last:
			return slot{}, full, nil
		default:
			return slot{}, took, fail("total", wire.ExitTempFail, "%d forks exist, WS_FORKS total is %d, and none is clean and idle: remove one of yours that is stopped: %s",
				n, limits.Total, stoppedBelow(tree, caller))
		}
	}
	if sl.id = freeID(tree, c.ids); sl.id == 0 {
		return slot{}, took, fail("no-id", wire.ExitTempFail, "no id is left below %d", handles.IDTop)
	}
	c.mark(sl)
	return sl, took, nil
}

// ended is the count of creates and removals that ended, which a tree read before it may lack.
func (c *creates) ended() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.done
}

// mark records what a create took: its id, its parent as a source, and its pick.
func (c *creates) mark(sl slot) {
	if c.ids == nil {
		c.ids = map[int]bool{}
	}
	if c.sources == nil {
		c.sources = map[string]int{}
	}
	if c.removing == nil {
		c.removing = map[string]bool{}
	}
	c.ids[sl.id] = true
	c.sources[sl.parent]++
	if sl.victim != "" {
		c.removing[sl.victim] = true
	}
	c.pending++
}

// give returns what take took.
func (s *Service) give(sl slot) {
	c := &s.creating
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.ids, sl.id)
	delete(c.removing, sl.victim)
	delete(c.names, sl.id)
	if c.sources[sl.parent]--; c.sources[sl.parent] <= 0 {
		delete(c.sources, sl.parent)
	}
	c.pending--
	c.done++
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

// gone drops the fork from the removals in flight once Incus holds it no more, so that no count
// takes it away twice.
func (c *creates) gone(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.removing, name)
	c.done++
}

// held returns the forks that a removal holds and the parents that a create copies, which neither
// a create's pick nor a label reaches.
func (c *creates) held() (removing map[string]bool, sources map[string]int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return maps.Clone(c.removing), maps.Clone(c.sources)
}

// makeRoom removes the fork victim, where a create at the total picked one. It checks the pick
// again under the fork's start lock, as an exec or work may have come since. The pick's mark
// refuses each exec after. A pick that another removal took left the room made.
func (s *Service) makeRoom(ctx context.Context, victim string) error {
	if victim == "" {
		return nil
	}
	unlock := s.execs.locks.Lock(victim)
	defer unlock()
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		return err
	}
	n, held := tree.Node(victim)
	if !held {
		return nil
	}
	// Open execs are read after the guard's check, which may take minutes: an exec that came
	// meanwhile waits on the fork's lock, and would find its fork gone.
	if s.holds(ctx, s.Busy, n, true) || !s.holds(ctx, s.Clean, n, false) || s.OpenExecs(victim) > 0 {
		return fail("total", wire.ExitTempFail, "%s, the oldest clean and idle fork, took a command or work as this create picked it: try again", victim)
	}
	if err := s.Remove(ctx, nodeFork(n), n.Status == "Running"); err != nil {
		return fmt.Errorf("remove the oldest idle fork %s to make room: %w", victim, err)
	}
	s.Log(fmt.Sprintf("fork: removed %s, the oldest clean and idle fork, as WS_FORKS total was reached", victim))
	return nil
}

// oldestIdle returns the oldest fork that is clean and runs no command, or "" for none. It skips a
// fork that a removal holds or a create copies, one that holds a fork, one whose create is in
// flight, and the caller and those above it. Its checks run under no lock.
func (s *Service) oldestIdle(ctx context.Context, tree *Tree, caller string) string {
	removing, sources := s.creating.held()
	above := map[string]bool{caller: true}
	for _, up := range tree.Ancestors(caller) {
		above[up] = true
	}
	forks := slices.Clone(tree.Forks())
	slices.SortStableFunc(forks, func(a, b string) int {
		na, _ := tree.Node(a)
		nb, _ := tree.Node(b)
		return cmp.Or(na.State.Born.Compare(nb.State.Born), strings.Compare(a, b))
	})
	for _, name := range forks {
		n, _ := tree.Node(name)
		if above[name] || removing[name] || sources[name] > 0 || len(tree.Children(name)) > 0 || n.State.Born.IsZero() {
			continue
		}
		if !s.holds(ctx, s.Busy, n, true) && s.holds(ctx, s.Clean, n, false) {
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
