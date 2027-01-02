package daemon

import (
	"context"
	"strconv"
	"strings"
	"sync"

	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// inFlight holds the creates, removals and starts in flight, which no list of Incus shows yet.
// done counts the three that ended, as a tree read before one ended is stale to a count.
type inFlight struct {
	mu       sync.Mutex
	ids      map[int]bool
	pending  int
	done     int
	sources  map[string]int
	removing map[string]bool
	// names holds by id the name that each create gives, as a list shows its fork before it ends.
	names map[int]string
	// starting holds the forks whose start is in flight, which Incus lists Running from incus start
	// on, before the boot that the start waits for is over.
	starting map[string]bool
}

// Create makes a stopped fork of the caller for dir, or returns the caller's fork that holds label
// and makes none.
func (s *Service) Create(ctx context.Context, caller, label, dir string) (wire.CreateReply, error) {
	unlock := s.childLocks.Lock(caller)
	defer unlock()
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		return wire.CreateReply{}, err
	}
	parent, ok := tree.Node(caller)
	if !ok {
		return wire.CreateReply{}, errNotFound
	}
	if child := labelled(tree, caller, label); child != "" {
		// A removal may fail and keep the fork, so its label is not free until the removal ends.
		if removing, _ := s.inFlight.held(); removing[child] {
			return wire.CreateReply{}, fail("busy", wire.ExitTempFail, "%s, which holds that label, is being removed: try again", child)
		}
		if n, _ := tree.Node(child); n.State.Born.IsZero() {
			return wire.CreateReply{}, s.inFlight.unborn(n)
		}
		return wire.CreateReply{Fork: entryOf(tree, child)}, nil
	}
	// Both come before the create makes room, so that one they refuse removes no fork.
	guest, err := guestAbove(tree, caller)
	if err != nil {
		return wire.CreateReply{}, err
	}
	if err := holdVolumes(guest, parent); err != nil {
		return wire.CreateReply{}, err
	}
	tree, sl, err := s.take(ctx, caller)
	if err != nil {
		return wire.CreateReply{}, err
	}
	defer s.give(sl)
	if err := s.makeRoom(ctx, sl.victim); err != nil {
		return wire.CreateReply{}, err
	}
	name, err := s.nextName(ctx, tree, parent)
	if err != nil {
		return wire.CreateReply{}, err
	}
	s.inFlight.named(sl.id, name)
	f := Fork{Name: name, ID: sl.id, Parent: caller, Label: label, Born: s.Now().UTC(), Dir: dir}
	if err := s.Copy(ctx, guest, parent, f); err != nil {
		return wire.CreateReply{}, err
	}
	return wire.CreateReply{Fork: wire.Entry{Name: name, Parent: caller, Label: label, State: "stopped", Dir: dir,
		Depth: tree.Depth(caller) + 1}, New: true}, nil
}

// guestAbove returns the listed guest above parent, or parent itself where parent is that guest.
func guestAbove(tree *Tree, parent string) (Node, error) {
	root, ok := tree.Root(parent)
	if !ok {
		return Node{}, fail("no-guest", wire.ExitSoftware, "the fork %s has no listed guest above it: remove it on the host by ws ubuntu host forks remove %s", parent, parent)
	}
	guest, _ := tree.Node(root)
	return guest, nil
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
		return "", fail("name", wire.ExitNoPerm, "the fork's name %s is past 63 characters", name)
	}
	// incus config set fails where another write comes between its read and its update, as a batch of the
	// mounts may.
	if err := patch(ctx, s.M, parent.Name, edit{Config: map[string]string{KeySeq: strconv.Itoa(n)}}); err != nil {
		return "", err
	}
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

// unborn refuses a fork with no birth, whose parts' Created hooks may not have run. Its create is
// in flight, or stopped halfway as its undo failed, which a removal or the service's start mends.
func (c *inFlight) unborn(n Node) error {
	if !n.State.Born.IsZero() {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, making := range c.names {
		if making == n.Name {
			return fail("busy", wire.ExitTempFail, "%s is being made: try again", n.Name)
		}
	}
	return fail("halfway", wire.ExitSoftware, "the create of %s stopped halfway: remove it", n.Name)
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
	return wire.Entry{Name: name, Parent: n.State.Parent, Label: n.State.Label, State: strings.ToLower(n.Status),
		Dir: n.State.Dir, Depth: tree.Depth(name)}
}
