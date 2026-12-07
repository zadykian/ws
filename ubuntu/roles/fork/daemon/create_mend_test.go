package daemon

import (
	"testing"

	"github.com/zadykian/ws/ubuntu/handles"
)

// A fork takes the highest free id, and a guest the lowest. A host's run that read the instances
// before a copy so gives its new guest another id.
func TestForksTakeTheHighestFreeID(t *testing.T) {
	tree := treeOf(t, family(t))
	if got := freeID(tree, nil); got != handles.IDTop-1 {
		t.Errorf("freeID = %d, want %d", got, handles.IDTop-1)
	}
	if got := freeID(tree, map[int]bool{handles.IDTop - 1: true}); got != handles.IDTop-2 {
		t.Errorf("freeID past a taken id = %d, want %d", got, handles.IDTop-2)
	}
}
