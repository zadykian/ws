package daemon

import "github.com/zadykian/ws/ubuntu/roles/fork/wire"

// reloadOp is reload, the host's root alone: it reads the limits again and gives each guest that
// holds an id and a directory a listener. With check it changes nothing, and names the guests that
// lack one. Reload reads the tree under the service's lock, so the dispatcher reads none.
func reloadOp() Operation {
	op := Handle(wire.OpReload, OnRoot, nil, func(c *Call, args wire.ReloadRequest) (any, error) {
		return c.Svc.Reload(c.Ctx, args.Check)
	})
	op.needsTree = false
	return op
}
