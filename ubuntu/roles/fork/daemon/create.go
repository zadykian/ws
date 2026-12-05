package daemon

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// exitTempFail is the exit code of a create that a limit refuses for now, as sysexits.h gives it.
const exitTempFail = 75

// creates is what the creates in flight hold, which no list of Incus shows yet. It holds each
// parent's lock, the ids taken, their count, and the forks removed to make room.
type creates struct {
	mu       sync.Mutex
	parents  map[string]*sync.Mutex
	ids      map[int]bool
	pending  int
	removing map[string]bool
	// names holds by id the name that each create gives, as a list shows its fork before it ends.
	names map[int]string
}

// parentLock returns the lock of parent's creates, which keeps its numbers and its labels in order.
func (c *creates) parentLock(parent string) *sync.Mutex {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.parents == nil {
		c.parents = map[string]*sync.Mutex{}
	}
	if c.parents[parent] == nil {
		c.parents[parent] = &sync.Mutex{}
	}
	return c.parents[parent]
}

// slot is what one create took: its id, and the fork that it removes to make room, if any.
type slot struct {
	id     int
	victim string
}

// Create makes a stopped fork of the caller for dir, or returns the caller's fork that holds label
// and makes none.
func (s *Service) Create(ctx context.Context, caller, label, dir string) (wire.CreateReply, error) {
	lock := s.creating.parentLock(caller)
	lock.Lock()
	defer lock.Unlock()
	s.reader.Invalidate()
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		return wire.CreateReply{}, err
	}
	parent, ok := tree.Node(caller)
	if !ok {
		return wire.CreateReply{}, errNotFound
	}
	if child := labelled(tree, caller, label); child != "" {
		return wire.CreateReply{Fork: entryOf(tree, child)}, nil
	}
	sl, err := s.take(ctx, tree, caller)
	if err != nil {
		return wire.CreateReply{}, err
	}
	defer s.give(sl)
	if err := s.makeRoom(ctx, tree, sl.victim); err != nil {
		return wire.CreateReply{}, err
	}
	name, err := s.nextName(ctx, tree, parent)
	if err != nil {
		return wire.CreateReply{}, err
	}
	s.creating.named(sl.id, name)
	f := Fork{Name: name, ID: sl.id, Parent: caller, Label: label, Born: s.Now().UTC(), Dir: dir}
	if err := s.Copy(ctx, parent, f); err != nil {
		return wire.CreateReply{}, err
	}
	s.reader.Invalidate()
	return wire.CreateReply{Fork: wire.Entry{Name: name, Parent: caller, Label: label, State: "stopped", Dir: dir,
		Depth: tree.Depth(caller) + 1}, New: true}, nil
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
	running := 0
	for _, name := range forks {
		if n, _ := tree.Node(name); n.Status == "Running" {
			running++
		}
	}
	if running+c.pending >= limits.Running {
		return slot{}, fail("running", exitTempFail, "%d forks run or are being made, and WS_FORKS running is %d: stop one first", running+c.pending, limits.Running)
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

// nextName returns PARENT-N, N past each one the parent gave, and writes N to the parent before the
// copy, so that a failed copy never gives its N again.
func (s *Service) nextName(ctx context.Context, tree *Tree, parent Node) (string, error) {
	n := parent.State.Seq + 1
	for ; ; n++ {
		if _, held := tree.Node(handles.ForkName(parent.Name, n)); !held {
			break
		}
	}
	name := handles.ForkName(parent.Name, n)
	if !ValidName(name) {
		return "", fail("name", exitNoPerm, "the fork's name %s is past 63 characters", name)
	}
	if _, err := incus(ctx, s.M, editLimit, "config", "set", parent.Name, KeySeq+"="+strconv.Itoa(n)); err != nil {
		return "", err
	}
	s.reader.Invalidate()
	return name, nil
}

// freeID returns the highest id of the range that no instance holds and no create took, or 0. A
// host's run gives a new guest the lowest, from a list that may predate the copy, so the two meet
// only once the range is full.
func freeID(tree *Tree, taken map[int]bool) int {
	held := map[int]bool{}
	for _, name := range tree.Names() {
		n, _ := tree.Node(name)
		held[n.State.ID] = true
	}
	for id := handles.IDTop - 1; id > handles.IDBase; id-- {
		if !held[id] && !taken[id] {
			return id
		}
	}
	return 0
}

// labelled returns the parent's own fork that holds label, or "": a label is unique among one
// parent's forks alone.
func labelled(tree *Tree, parent, label string) string {
	for _, child := range tree.Children(parent) {
		if n, _ := tree.Node(child); label != "" && n.State.Label == label {
			return child
		}
	}
	return ""
}

// stoppedBelow names the caller's stopped forks, which a refusal at the total offers for removal.
func stoppedBelow(tree *Tree, caller string) string {
	var out []string
	for _, name := range tree.Subtree(caller) {
		if n, _ := tree.Node(name); n.Status != "Running" {
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		return "none"
	}
	return strings.Join(out, ", ")
}

// entryOf is the fork name as list shows it.
func entryOf(tree *Tree, name string) wire.Entry {
	n, _ := tree.Node(name)
	e := wire.Entry{Name: name, Parent: n.State.Parent, Label: n.State.Label, State: strings.ToLower(n.Status), Depth: tree.Depth(name)}
	if len(n.State.Dirs) > 0 {
		e.Dir = n.State.Dirs[0]
	}
	return e
}
