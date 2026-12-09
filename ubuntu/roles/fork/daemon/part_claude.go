package daemon

import (
	"context"
	"fmt"

	"github.com/zadykian/ws/ubuntu/handles"
)

// claudePart gives a fork the claude volume of its listed guest, which every fork of the tree
// mounts. A copy keeps the parent's device, which names it already, so the part names it again from
// the root and fails the create where the root holds none. A fork's removal leaves the volume.
func claudePart(s *Service) Part {
	return Part{
		Name: "claude",
		Copy: func(ctx context.Context, plan *CopyPlan, _ Fork) error {
			tree, err := s.reader.Tree(ctx)
			if err != nil {
				return err
			}
			root, ok := tree.Root(plan.Parent.Name)
			if !ok {
				return fmt.Errorf("the parent %s has no listed guest above it", plan.Parent.Name)
			}
			guest, _ := tree.Node(root)
			if _, held := guest.Devices[handles.ClaudeDevice]; !held {
				return fmt.Errorf("the guest %s holds no device %s, so its forks share no claude files: "+
					"run ws ubuntu host setup, which adds it", root, handles.ClaudeDevice)
			}
			plan.Set(handles.ClaudeDevice, "source", handles.ClaudeVolume(root))
			return nil
		},
	}
}
