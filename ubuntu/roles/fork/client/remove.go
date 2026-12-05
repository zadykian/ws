package client

import (
	"context"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// Remove asks the service at socket to remove a fork below the caller, by its name or its label. A
// fork that holds work stays unless force, and one with forks of its own unless tree.
func Remove(ctx context.Context, socket string, req wire.RemoveRequest) (wire.RemoveReply, error) {
	var reply wire.RemoveReply
	err := Call(ctx, socket, wire.OpRemove, req, &reply, nil)
	return reply, err
}
