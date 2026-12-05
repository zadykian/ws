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

// Ancestors returns the instances above name, its parent first, up to its listed guest. A walk
// that leaves the tree, meets a name twice or passes maxWalk ends there.
func (t *Tree) Ancestors(name string) []string {
	var out []string
	seen := map[string]bool{name: true}
	for at := name; len(out) < maxWalk; {
		p := t.nodes[at].State.Parent
		if _, ok := t.nodes[p]; !ok || seen[p] {
			break
		}
		seen[p] = true
		out = append(out, p)
		at = p
	}
	return out
}
