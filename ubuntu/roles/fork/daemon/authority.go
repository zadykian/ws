package daemon

import (
	"fmt"
	"regexp"
	"slices"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// The exit codes of a fail, as sysexits.h gives them.
const (
	exitSoftware = 70
	exitNoInput  = 66
	exitNoPerm   = 77
)

// fail returns a Fail of the code, with its message and its exit code.
func fail(code string, exit int, format string, a ...any) wire.Fail {
	return wire.Fail{Code: code, Message: fmt.Sprintf(format, a...), Exit: exit}
}

// errNotFound is the fail for a name that the caller may not reach. A name that no instance holds
// and one of another guest's fail alike, so that no name leaks.
var errNotFound = fail("not-found", exitNoInput, "no such fork")

// Caller is who a connection came from: the guest or the fork whose directory holds the listener
// that took it, or the host's root.
type Caller struct {
	Name string
	Root bool
}

// Scope is what an operation may reach.
type Scope int

// The scopes. An operation declares one, so that the dispatcher checks every name before the
// operation runs, and no other path leads to an instance. Zero is no scope, which is a fault.
const (
	// OnNone names no instance: list shows the caller's own subtree.
	OnNone Scope = iota + 1
	// OnSelf acts on the caller, a guest or a fork. The host's root has none.
	OnSelf
	// OnSubtree acts on the forks strictly below the caller. The host's root reaches every fork.
	OnSubtree
	// OnRoot is the host's root alone.
	OnRoot
)

// nameForm is an instance's name: a guest's or a fork's, 63 characters at most.
var nameForm = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)

// ValidName reports whether name takes an instance's form. A guest's word that fails it reaches no
// instance, and reads as a name that none holds.
func ValidName(name string) bool { return nameForm.MatchString(name) }

// Authorize checks that the caller may act on each name by scope. A name that the caller may not
// reach fails as one that no instance holds.
func (t *Tree) Authorize(c Caller, s Scope, names []string) error {
	switch s {
	case OnNone:
		return nil
	case OnRoot:
		if !c.Root {
			return fail("root-only", exitNoPerm, "only the host's root may do this")
		}
		return nil
	case OnSelf:
		if c.Root {
			return fail("no-caller", exitNoPerm, "the host's root is no guest: name a guest or a fork")
		}
		if slices.ContainsFunc(names, func(n string) bool { return n != c.Name }) {
			return errNotFound
		}
		return nil
	case OnSubtree:
		return t.authorizeBelow(c, names)
	}
	return fail("bad-scope", exitSoftware, "an operation holds no scope")
}

// authorizeBelow checks that each name is a fork below the caller, or any fork for root.
func (t *Tree) authorizeBelow(c Caller, names []string) error {
	var below []string
	if !c.Root {
		below = t.Subtree(c.Name)
	}
	for _, n := range names {
		node, held := t.nodes[n]
		if !ValidName(n) || !held || !node.State.IsFork() || (!c.Root && !slices.Contains(below, n)) {
			return errNotFound
		}
	}
	return nil
}
