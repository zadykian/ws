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

// kept returns the answer that a stopped fork's last stop kept. It holds where both it and the
// service's stop are later than Incus's last start, whoever made that start. Else the fork ran, or
// was stopped, outside the service, and its answer is unchecked. So is that of an instance with no
// start: root's incus copy keeps the fork's keys, but its last start is 1970.
func kept(n Node) Guard {
	g := n.State.Guard
	switch {
	case g == nil:
		return unchecked(time.Time{}, "no stop of the service checked it")
	case n.LastUsed.Unix() <= 0:
		return unchecked(g.At, "Incus holds no start of it, so its answer may be another fork's")
	case !g.At.After(n.LastUsed) || !n.State.Stopped.After(n.LastUsed):
		return unchecked(g.At, "it ran or stopped outside the service since its last check")
	}
	return *g
}
