package daemon

import (
	"context"
	"time"
)

// guardOf is the guard's answer of the fork: a running fork is checked now, and a stopped one reads
// the answer that its last stop kept.
func (s *Service) guardOf(ctx context.Context, n Node) Guard {
	if n.Status == "Running" {
		return s.check(ctx, n)
	}
	return kept(n)
}

// clean is the service's Clean: the fork holds no work but what its birth gave it. An unchecked
// fork is not clean.
func (s *Service) clean(ctx context.Context, n Node) (bool, error) {
	return s.guardOf(ctx, n).Clean, nil
}

// kept returns the answer that a stopped fork's last stop kept, where it holds: written since the
// fork's last start, and the fork stopped by the service since. Else the fork ran, or was stopped,
// outside the service, and its answer is unchecked. Incus's own time of the start counts beside the
// service's stamp, as a start that the service missed has no stamp.
func kept(n Node) Guard {
	st, g := n.State, n.State.Guard
	switch {
	case g == nil:
		return unchecked(time.Time{}, "no stop of the service checked it")
	case st.Stopped.IsZero() || st.Stopped.Before(st.Started) || g.At.Before(st.Started) || n.LastUsed.After(g.At):
		return unchecked(g.At, "it ran or stopped outside the service since its last check")
	}
	return *g
}
