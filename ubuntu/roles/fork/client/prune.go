package client

import (
	"context"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// Prune asks the service at root's socket to remove the forks stopped past WS_FORKS keep that hold
// no work.
func Prune(ctx context.Context, socket string) (wire.PruneReply, error) {
	var reply wire.PruneReply
	err := Call(ctx, socket, wire.OpPrune, nil, &reply, nil)
	return reply, err
}
