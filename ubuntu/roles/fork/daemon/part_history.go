package daemon

import (
	"context"
	"fmt"

	"github.com/zadykian/ws/ubuntu/handles"
)

// historyPart gives a fork the history volume of its listed guest, as claudePart gives claude's.
// A fork cut before the volume holds no device for the copy to name, so a cut from it fails with
// its fix rather than Incus's error. A fork's removal leaves the volume.
func historyPart(s *Service) Part {
	return Part{
		Name: "history",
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
			if _, held := guest.Devices[handles.HistoryDevice]; !held {
				return fmt.Errorf("the guest %s holds no device %s: run ws ubuntu host setup", root, handles.HistoryDevice)
			}
			if _, held := plan.Parent.Devices[handles.HistoryDevice]; !held {
				return fmt.Errorf("the fork %s predates the history volume: cut from %s, or remove the fork and cut it again",
					plan.Parent.Name, root)
			}
			plan.Set(handles.HistoryDevice, "source", handles.HistoryVolume(root))
			return nil
		},
	}
}
