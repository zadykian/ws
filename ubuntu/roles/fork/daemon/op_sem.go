package daemon

import "github.com/zadykian/ws/ubuntu/roles/fork/wire"

// semRunOp is sem.run: a slot of a semaphore, held while the caller's connection is open. The lease
// is the connection, so a client's exit, crash or kill frees the slot, as does the service's stop.
// The dispatcher reads the connection, and a read that returns ends the call. It reads no tree, so
// a slow Incus holds up no slot.
func semRunOp() Operation {
	op := Handle(wire.OpSemRun, OnNone, nil, func(c *Call, args wire.SemRunRequest) (any, error) {
		lease, err := c.Svc.sems.Enter(args.Name, c.Caller.label())
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		if err := c.Svc.sems.Wait(c.Ctx, lease, c.Note); err != nil {
			if c.Ctx.Err() != nil {
				return nil, fail("gone", wire.ExitSoftware, "the client closed before its turn")
			}
			return nil, err
		}
		if err := c.Send(wire.TypeGranted, nil); err != nil {
			return nil, fail("gone", wire.ExitSoftware, "the client closed as its turn came")
		}
		<-c.Ctx.Done()
		return struct{}{}, nil
	})
	op.needsTree = false
	return op
}

// semListOp is sem.list: every semaphore's holders and waiters, as the semaphores are the host's.
// A caller sees the other guests' names there, and nothing more of them.
func semListOp() Operation {
	op := Handle(wire.OpSemList, OnNone, nil, func(c *Call, _ struct{}) (any, error) {
		return wire.SemListReply{Semaphores: c.Svc.sems.List()}, nil
	})
	op.needsTree = false
	return op
}
