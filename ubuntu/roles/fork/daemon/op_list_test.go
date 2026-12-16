package daemon

import (
	"slices"
	"testing"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

func listFor(t *testing.T, caller Caller) []wire.Entry {
	t.Helper()
	tree := treeOf(t, family(t))
	out, err := listOp().run(&Call{Ctx: t.Context(), Caller: caller, Tree: tree}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return out.(wire.ListReply).Forks
}

func names(entries []wire.Entry) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Name)
	}
	return out
}

func TestListShowsOnlyTheSubtree(t *testing.T) {
	t.Parallel()
	for caller, want := range map[string][]string{
		"a": {"a-1", "a-2", "a-1-1"}, "a-1": {"a-1-1"}, "b": {"b-1"}, "b-1": {}, "ghost": {},
	} {
		if got := names(listFor(t, Caller{Name: caller})); !slices.Equal(got, want) && len(got)+len(want) > 0 {
			t.Errorf("%s lists %v, want %v", caller, got, want)
		}
	}
}

func TestListStateAndFirstDirectory(t *testing.T) {
	t.Parallel()
	got := listFor(t, Caller{Name: "a"})
	want := []wire.Entry{
		{Name: "a-1", Parent: "a", Label: "first", State: "running", Dir: "/forks/a-1", Depth: 1},
		{Name: "a-2", Parent: "a", State: "stopped", Depth: 1},
		{Name: "a-1-1", Parent: "a-1", State: "running", Depth: 2},
	}
	if !slices.Equal(got, want) {
		t.Errorf("list = %+v, want %+v", got, want)
	}
}

func TestRootListsAll(t *testing.T) {
	t.Parallel()
	if got := names(listFor(t, Caller{Root: true})); !slices.Equal(got, []string{"a-1", "a-2", "b-1", "a-1-1"}) {
		t.Errorf("root lists %v, want every fork", got)
	}
}

// A list with nothing to show is an empty list, never null.
func TestListOfNoForksIsAnEmptyArray(t *testing.T) {
	t.Parallel()
	if got := listFor(t, Caller{Name: "b-1"}); got == nil || len(got) != 0 {
		t.Errorf("list = %#v, want an empty slice", got)
	}
}
