package client

import (
	"context"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// Create asks the service at socket for a fork of the caller, made for dir. Where one of the
// caller's forks holds label, it returns that one and makes none. The fork is left stopped.
func Create(ctx context.Context, socket, label, dir string) (wire.CreateReply, error) {
	var reply wire.CreateReply
	err := Call(ctx, socket, wire.OpCreate, wire.CreateRequest{Label: label, Dir: dir}, &reply, nil)
	return reply, err
}
