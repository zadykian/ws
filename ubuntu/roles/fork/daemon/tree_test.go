package daemon

import (
	"slices"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

func TestTreeReadsParents(t *testing.T) {
	tree := treeOf(t, family(t))
	if got := tree.Subtree("a"); !slices.Equal(got, []string{"a-1", "a-2", "a-1-1"}) {
		t.Errorf("Subtree(a) = %v, want its forks level by level", got)
	}
	if got := tree.Subtree("a-1"); !slices.Equal(got, []string{"a-1-1"}) {
		t.Errorf("Subtree(a-1) = %v", got)
	}
	if got := tree.Subtree("missing"); len(got) != 0 {
		t.Errorf("Subtree(missing) = %v", got)
	}
	for name, depth := range map[string]int{"a": 0, "a-1": 1, "a-1-1": 2, "b-1": 1} {
		if got := tree.Depth(name); got != depth {
			t.Errorf("Depth(%s) = %d, want %d", name, got, depth)
		}
	}
	if got := tree.Forks(); !slices.Equal(got, []string{"a-1", "a-2", "b-1", "a-1-1"}) {
		t.Errorf("Forks = %v, want them by depth and name", got)
	}
}

// Two forks that name each other as parent end a walk, down and up.
func TestSubtreeEndsOnACycle(t *testing.T) {
	tree := treeOf(t, incusList(t,
		held{name: "x", id: 900001, parent: "y"}, held{name: "y", id: 900002, parent: "x"}, held{name: "z", id: 900003, parent: "z"}))
	if got := tree.Subtree("x"); !slices.Equal(got, []string{"y"}) {
		t.Errorf("Subtree(x) = %v, want y alone", got)
	}
	if got := tree.Subtree("z"); len(got) != 0 {
		t.Errorf("Subtree(z) = %v, want none: a fork is no child of itself", got)
	}
	for name, want := range map[string]int{"x": 1, "z": 0} {
		if d := tree.Depth(name); d != want || d != len(tree.Ancestors(name)) {
			t.Errorf("Depth(%s) = %d, want %d, the length of its ancestors", name, d, want)
		}
	}
}

// The ancestors run from the parent to the listed guest, and a cycle or a gap ends them.
func TestAncestorsEndOnACycle(t *testing.T) {
	tree := treeOf(t, family(t))
	if got := tree.Ancestors("a-1-1"); !slices.Equal(got, []string{"a-1", "a"}) {
		t.Errorf("Ancestors(a-1-1) = %v, want a-1, a", got)
	}
	if got := tree.Ancestors("a"); len(got) != 0 {
		t.Errorf("Ancestors(a) = %v, want none", got)
	}
	cycle := treeOf(t, incusList(t,
		held{name: "x", id: 900001, parent: "y"}, held{name: "y", id: 900002, parent: "x"}, held{name: "z", id: 900003, parent: "z"},
		held{name: "o", id: 900004, parent: "gone"}))
	for name, want := range map[string][]string{"x": {"y"}, "z": nil, "o": nil} {
		if got := cycle.Ancestors(name); !slices.Equal(got, want) {
			t.Errorf("Ancestors(%s) = %v, want %v", name, got, want)
		}
	}
}

// A fork whose parent is gone is below no guest, so it shows to the host's root alone.
func TestOrphanShowsToRootAlone(t *testing.T) {
	tree := treeOf(t, incusList(t, held{name: "a", id: 900001}, held{name: "lost-1", id: 900002, parent: "lost"}))
	if got := tree.Subtree("a"); len(got) != 0 {
		t.Errorf("Subtree(a) = %v, want none", got)
	}
	if got := tree.Forks(); !slices.Equal(got, []string{"lost-1"}) {
		t.Errorf("Forks = %v, want the orphan for the root", got)
	}
	if got := tree.Subtree("lost"); len(got) != 0 {
		t.Errorf("Subtree(lost) = %v, want none: no instance holds the name", got)
	}
}

// The tree is read once in its TTL, and again after a write drops it.
func TestReaderKeepsTheTreeForItsTTL(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[listCommand] = effecttest.Result{Out: family(t)}
	now := time.Unix(1000, 0)
	r := &Reader{M: m, Now: func() time.Time { return now }, TTL: 2 * time.Second}
	reads := func() int {
		n := 0
		for _, c := range m.Calls {
			if c == "run "+listCommand {
				n++
			}
		}
		return n
	}
	for range 3 {
		if _, err := r.Tree(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if reads() != 1 {
		t.Errorf("%d reads in the TTL, want 1", reads())
	}
	now = now.Add(3 * time.Second)
	_, _ = r.Tree(t.Context())
	r.Invalidate()
	_, _ = r.Tree(t.Context())
	if reads() != 3 {
		t.Errorf("%d reads after the TTL and a write, want 3", reads())
	}
}

func TestParseStateReadsItsKeysAndIgnoresABadOne(t *testing.T) {
	s := ParseState(map[string]string{KeyID: "900003", KeyParent: "a", KeyLabel: "x", KeyDirs: `["/forks/a-1"]`})
	if s.ID != 900003 || !s.IsFork() || s.Label != "x" || !slices.Equal(s.Dirs, []string{"/forks/a-1"}) {
		t.Errorf("State = %+v", s)
	}
	bad := ParseState(map[string]string{KeyID: "x", KeyDirs: "not json"})
	if bad.ID != 0 || bad.Dirs != nil || bad.IsFork() {
		t.Errorf("a bad key gave %+v, want zero", bad)
	}
}
