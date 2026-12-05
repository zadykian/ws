package daemon

// Root returns the listed guest that name descends from, or name itself for a listed guest. A
// fork whose line of parents leaves the tree, or runs past maxWalk, has none.
func (t *Tree) Root(name string) (string, bool) {
	at := name
	for range maxWalk + 1 {
		n, ok := t.nodes[at]
		if !ok {
			return "", false
		}
		if !n.State.IsFork() {
			return at, true
		}
		at = n.State.Parent
	}
	return "", false
}
