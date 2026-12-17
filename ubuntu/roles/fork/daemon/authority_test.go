package daemon

import (
	"errors"
	"strings"
	"testing"
)

func TestAuthority(t *testing.T) {
	t.Parallel()
	tree := treeOf(t, family(t))
	a, a1, b := Caller{Name: "a"}, Caller{Name: "a-1"}, Caller{Name: "b"}
	root := Caller{Root: true}
	for _, c := range []struct {
		why    string
		caller Caller
		name   string
		ok     bool
	}{
		{"a guest reaches its fork", a, "a-1", true},
		{"a guest reaches a fork of its fork", a, "a-1-1", true},
		{"a fork reaches its own fork", a1, "a-1-1", true},
		{"a guest never reaches itself", a, "a", false},
		{"a fork never reaches itself", a1, "a-1", false},
		{"a fork never reaches its sibling", a1, "a-2", false},
		{"a fork never reaches its parent", a1, "a", false},
		{"another guest's fork", b, "a-1", false},
		{"a name that none holds", a, "ghost", false},
		{"a name that is no name", a, "a-1; rm", false},
		{"a name of a path", a, "../a-1", false},
		{"a name that is too long", a, strings.Repeat("x", 64), false},
		{"root reaches any fork", root, "b-1", true},
		{"root reaches no guest, only forks", root, "a", false},
		{"root has no name that none holds", root, "ghost", false},
	} {
		err := tree.Authorize(c.caller, OnSubtree, []string{c.name})
		if (err == nil) != c.ok {
			t.Errorf("%s: Authorize = %v, want ok %v", c.why, err, c.ok)
		}
		if err != nil && !errors.Is(err, errNotFound) {
			t.Errorf("%s: %v, want the one fail of a name that is not there", c.why, err)
		}
	}
	// A foreign name and a missing one fail alike, so that no name leaks.
	foreign := tree.Authorize(b, OnSubtree, []string{"a-1"})
	missing := tree.Authorize(b, OnSubtree, []string{"ghost"})
	if !errors.Is(foreign, missing) {
		t.Errorf("a foreign name fails as %v and a missing one as %v", foreign, missing)
	}
	for _, c := range []struct {
		scope  Scope
		caller Caller
		names  []string
		ok     bool
	}{
		{OnNone, a, nil, true}, {OnNone, root, nil, true},
		{OnSelf, a, nil, true}, {OnSelf, a, []string{"a"}, true}, {OnSelf, a, []string{"a-1"}, false}, {OnSelf, root, nil, false},
		{OnRoot, root, nil, true}, {OnRoot, a, nil, false}, {Scope(0), root, nil, false},
	} {
		if err := tree.Authorize(c.caller, c.scope, c.names); (err == nil) != c.ok {
			t.Errorf("scope %d for %+v naming %v = %v, want ok %v", c.scope, c.caller, c.names, err, c.ok)
		}
	}
}

// A fork whose parent is gone is the host's root's alone.
func TestAuthorityOfAnOrphan(t *testing.T) {
	t.Parallel()
	tree := treeOf(t, incusList(t, held{name: "a", id: 900001}, held{name: "lost-1", id: 900002, parent: "lost"}))
	if err := tree.Authorize(Caller{Name: "a"}, OnSubtree, []string{"lost-1"}); !errors.Is(err, errNotFound) {
		t.Errorf("a guest reaches an orphan: %v", err)
	}
	// A caller that no instance holds, as a guest does between its removal and the reload, has no
	// forks.
	if err := tree.Authorize(Caller{Name: "lost"}, OnSubtree, []string{"lost-1"}); !errors.Is(err, errNotFound) {
		t.Errorf("a name that no instance holds reaches an orphan: %v", err)
	}
	if err := tree.Authorize(Caller{Root: true}, OnSubtree, []string{"lost-1"}); err != nil {
		t.Errorf("root does not reach an orphan: %v", err)
	}
}
