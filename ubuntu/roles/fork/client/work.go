package client

import (
	"context"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// Work asks the service at the host's own socket for what it runs now.
func Work(ctx context.Context, socket string) (wire.WorkReply, error) {
	return call[wire.WorkReply](ctx, socket, wire.OpWork, nil, nil)
}
