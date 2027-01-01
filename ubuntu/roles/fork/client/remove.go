package client

import (
	"context"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// Remove asks the service at socket to remove a fork below the caller, by its name or its label. A
// fork that runs a command or holds work stays unless req.Force, and one with forks unless req.Tree.
func Remove(ctx context.Context, socket string, req wire.RemoveRequest) (wire.RemoveReply, error) {
	return call[wire.RemoveReply](ctx, socket, wire.OpRemove, req, nil)
}
