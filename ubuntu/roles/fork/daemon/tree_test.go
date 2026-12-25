package daemon

import (
	"context"
	"slices"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

func TestTreeReadsParents(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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

// Each read lists Incus, so a write between two reads shows in the second.
func TestReaderListsAtEachRead(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[listCommand] = effecttest.Result{Out: family(t)}
	r := &Reader{M: m}
	before, err := r.Tree(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA())}
	after, err := r.Tree(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, held := before.Node("a-1"); !held {
		t.Fatal("the first read lacks a-1")
	}
	if _, held := after.Node("a-1"); held {
		t.Error("the second read holds a-1, which Incus no longer lists")
	}
}

// heldLists holds each list until release closes, answers the first with first and the rest with
// later, and counts the lists that run together.
type heldLists struct {
	*effecttest.Machine
	first, later     []byte
	started, release chan struct{}

	mu             sync.Mutex
	runs, in, peak int
}

func (h *heldLists) Run(context.Context, string, ...string) ([]byte, error) {
	h.mu.Lock()
	h.runs, h.in = h.runs+1, h.in+1
	n := h.runs
	h.peak = max(h.peak, h.in)
	h.mu.Unlock()
	h.started <- struct{}{}
	<-h.release
	h.mu.Lock()
	h.in--
	h.mu.Unlock()
	if n == 1 {
		return h.first, nil
	}
	return h.later, nil
}

// Reads that ask while a list runs share the next one, which starts after they asked. One list
// runs at a time, and a read still sees each write before it.
func TestReaderRunsOneListAtATime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const waiting = 8
		h := &heldLists{Machine: effecttest.NewMachine(), first: family(t), later: instanceList(t, guestA()),
			started: make(chan struct{}, waiting+1), release: make(chan struct{})}
		r := &Reader{M: h}
		trees := make(chan *Tree, waiting+1)
		read := func() {
			tree, err := r.Tree(t.Context())
			if err != nil {
				t.Error(err)
			}
			trees <- tree
		}
		go read()
		<-h.started
		for range waiting {
			go read()
		}
		// Each of them now waits its turn behind the first list.
		synctest.Wait()
		close(h.release)
		stale := 0
		for range waiting + 1 {
			if tree := <-trees; tree != nil {
				if _, held := tree.Node("a-1"); held {
					stale++
				}
			}
		}
		if stale != 1 {
			t.Errorf("%d reads got the first list, want the first read alone", stale)
		}
		if h.peak != 1 || h.runs != 2 {
			t.Errorf("lists = %d, %d of them at once; want 2, one at a time", h.runs, h.peak)
		}
	})
}

func TestParseStateReadsItsKeysAndIgnoresABadOne(t *testing.T) {
	t.Parallel()
	s := ParseState(map[string]string{KeyID: "900003", KeyParent: "a", KeyLabel: "x", KeyDirs: `["/forks/a-1"]`})
	if s.ID != 900003 || !s.IsFork() || s.Label != "x" || !slices.Equal(s.Dirs, []string{"/forks/a-1"}) {
		t.Errorf("State = %+v", s)
	}
	bad := ParseState(map[string]string{KeyID: "x", KeyDirs: "not json"})
	if bad.ID != 0 || bad.Dirs != nil || bad.IsFork() {
		t.Errorf("a bad key gave %+v, want zero", bad)
	}
}

func TestRootWalksUpToTheListedGuest(t *testing.T) {
	t.Parallel()
	tree := treeOf(t, family(t))
	for name, want := range map[string]string{"a": "a", "a-1": "a", "a-1-1": "a", "b-1": "b", "gone": ""} {
		if got, _ := tree.Root(name); got != want {
			t.Errorf("Root(%s) = %q, want %q", name, got, want)
		}
	}
	orphan := treeOf(t, incusList(t, held{name: "x-1", id: 900009, parent: "x"}))
	if got, ok := orphan.Root("x-1"); ok {
		t.Errorf("an orphan's root = %q, want none", got)
	}
}
