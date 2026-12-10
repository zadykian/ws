package daemon

import (
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// listBound bounds a list, which reads the tree.
const listBound = 30 * time.Second

// listOp is list: the forks below the caller, or every fork for the host's root, with each one's
// state and the first directory that a command started in.
func listOp() Operation {
	op := Handle(wire.OpList, OnNone, nil, func(c *Call, _ struct{}) (any, error) {
		names := c.Tree.Forks()
		if !c.Caller.Root {
			below := c.Tree.Subtree(c.Caller.Name)
			names = keepIn(names, below)
		}
		reply := wire.ListReply{Forks: []wire.Entry{}}
		for _, name := range names {
			reply.Forks = append(reply.Forks, entryOf(c.Tree, name))
		}
		return reply, nil
	})
	op.Within = listBound
	return op
}

// keepIn returns the names that are in keep, in their order.
func keepIn(names, keep []string) []string {
	held := make(map[string]bool, len(keep))
	for _, k := range keep {
		held[k] = true
	}
	var out []string
	for _, n := range names {
		if held[n] {
			out = append(out, n)
		}
	}
	return out
}
