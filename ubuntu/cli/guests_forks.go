package cli

import (
	"context"

	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/daemon"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// rootForks is the host's fork service, as root asks it.
type rootForks struct{}

func (rootForks) Reload(ctx context.Context) error {
	_, err := client.Reload(ctx, daemon.RootSocket, false)
	return err
}

func (rootForks) List(ctx context.Context) ([]wire.Entry, error) {
	return client.List(ctx, daemon.RootSocket)
}

func (rootForks) Remove(ctx context.Context, req wire.RemoveRequest) (wire.RemoveReply, error) {
	return client.Remove(ctx, daemon.RootSocket, req)
}
