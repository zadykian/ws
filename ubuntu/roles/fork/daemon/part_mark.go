package daemon

import (
	"context"
	_ "embed"

	"github.com/zadykian/ws/ubuntu/handles"
)

// forkRules is what claude loads into each session of a fork, beside the guest's rules that the
// clone holds.
//
//go:embed ws-fork.md
var forkRules string

// markPart leaves the file handles.ForkMark in the stopped fork, its own name: a clone of a fork
// holds its parent's, which the create replaces. Then it leaves handles.ForkRules, in the
// directory that the guest's setup made. No undo: the instance's deletion takes the files.
func markPart(s *Service) Part {
	return Part{
		Name: "mark",
		Created: func(ctx context.Context, f Fork) error {
			if err := pushText(ctx, s.M, f.Name+handles.ForkMark, f.Name+"\n"); err != nil {
				return err
			}
			return pushText(ctx, s.M, f.Name+handles.ForkRules, forkRules)
		},
	}
}
