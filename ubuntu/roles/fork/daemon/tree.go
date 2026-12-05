package daemon

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
)

// maxWalk bounds a walk up the tree, so that a cycle of parents ends.
const maxWalk = 16

// Node is an instance of the tree.
type Node struct {
	Name   string
	Status string
	State  State
	// Devices are the instance's own, which a fork's copy lays its keys over.
	Devices map[string]map[string]string
	// LastUsed is Incus's time of its last start, which marks a start outside the service too.
	LastUsed time.Time
}

// Tree is the instances and the parents that their keys name, read at one time. A walk down never
// meets an instance twice, and a walk up ends at maxWalk, so a cycle in the keys ends too.
type Tree struct {
	nodes    map[string]Node
	children map[string][]string
}

// NewTree builds the tree of the instances.
func NewTree(all []Instance) *Tree {
	t := &Tree{nodes: map[string]Node{}, children: map[string][]string{}}
	for _, i := range all {
		t.nodes[i.Name] = Node{Name: i.Name, Status: i.Status, State: ParseState(i.Config), Devices: i.Devices, LastUsed: i.LastUsed}
	}
	for _, name := range t.Names() {
		if p := t.nodes[name].State.Parent; p != "" {
			t.children[p] = append(t.children[p], name)
		}
	}
	return t
}

// Names returns every instance's name, sorted.
func (t *Tree) Names() []string {
	return slices.Sorted(func(yield func(string) bool) {
		for name := range t.nodes {
			if !yield(name) {
				return
			}
		}
	})
}

// Node returns the instance called name.
func (t *Tree) Node(name string) (Node, bool) {
	n, ok := t.nodes[name]
	return n, ok
}

// Subtree returns the forks strictly below name, level by level and by name within a level. A name
// that no instance holds, or that holds no fork, has none.
func (t *Tree) Subtree(name string) []string {
	if _, held := t.nodes[name]; !held {
		return nil
	}
	seen := map[string]bool{name: true}
	var out []string
	for level := []string{name}; len(level) > 0; {
		var next []string
		for _, parent := range level {
			for _, child := range t.children[parent] {
				if !seen[child] {
					seen[child] = true
					next = append(next, child)
				}
			}
		}
		out = append(out, next...)
		level = next
	}
	return out
}

// Resolve returns the name that word stands for, to the caller. Where word names no fork below it,
// that is the nearest fork below it whose label is word, then by name. Labels are unique among one
// parent's forks alone, and root has no subtree, so for root word stands for itself. An unlabelled
// fork's label is empty, so an empty word stands for itself too.
func (t *Tree) Resolve(c Caller, word string) string {
	if c.Root || word == "" {
		return word
	}
	below := t.Subtree(c.Name)
	if slices.Contains(below, word) {
		return word
	}
	for _, name := range below {
		if t.nodes[name].State.Label == word {
			return name
		}
	}
	return word
}

// Children returns the forks made from name, by name.
func (t *Tree) Children(name string) []string { return slices.Clone(t.children[name]) }

// Forks returns every fork's name, orphans too, by depth and by name.
func (t *Tree) Forks() []string {
	var forks []string
	for _, name := range t.Names() {
		if t.nodes[name].State.IsFork() {
			forks = append(forks, name)
		}
	}
	slices.SortStableFunc(forks, func(a, b string) int { return t.Depth(a) - t.Depth(b) })
	return forks
}

// Depth counts the parents above name that the tree holds: a listed guest is 0. A fork whose parent
// is missing counts up to that gap.
func (t *Tree) Depth(name string) int {
	depth := 0
	for at := name; depth < maxWalk; depth++ {
		p := t.nodes[at].State.Parent
		if _, ok := t.nodes[p]; !ok || p == "" {
			break
		}
		at = p
	}
	return depth
}

// Top returns the listed guest above name, or the highest instance above it that the tree holds.
func (t *Tree) Top(name string) string {
	at := name
	for range maxWalk {
		p := t.nodes[at].State.Parent
		if _, ok := t.nodes[p]; !ok || p == "" {
			break
		}
		at = p
	}
	return at
}

// Reader reads the tree from Incus and keeps it for a short time, as a burst of calls would
// each list every instance. A write of the service drops it.
type Reader struct {
	M   effect.Machine
	Now func() time.Time
	TTL time.Duration

	mu   sync.Mutex
	tree *Tree
	at   time.Time
}

// Tree returns the tree, from Incus where the kept one is older than the TTL.
func (r *Reader) Tree(ctx context.Context) (*Tree, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tree != nil && r.Now().Sub(r.at) < r.TTL {
		return r.tree, nil
	}
	all, err := Instances(ctx, r.M)
	if err != nil {
		return nil, err
	}
	r.tree, r.at = NewTree(all), r.Now()
	return r.tree, nil
}

// Invalidate drops the kept tree.
func (r *Reader) Invalidate() {
	r.mu.Lock()
	r.tree = nil
	r.mu.Unlock()
}
