package daemon

import (
	"context"

	"github.com/zadykian/ws/ubuntu/handles"
)

// markPart leaves the file handles.ForkMark in the stopped fork, its own name: a clone of a fork
// holds its parent's, which the create replaces. No undo: the instance's deletion takes the file.
func markPart(s *Service) Part {
	return Part{
		Name: "mark",
		Created: func(ctx context.Context, f Fork) error {
			return pushText(ctx, s.M, f.Name+handles.ForkMark, f.Name+"\n")
		},
	}
}
