package daemon

import (
	"context"
	"fmt"
	"slices"
	"time"
)

// keepPace holds when the keep pass last ran, and when it last named the forks that stay. The loop
// of the idle sweep alone holds it, so a restart of the service runs the pass at its first turn.
type keepPace struct{ ran, named time.Time }

// keepNamesEvery is how often the journal names the forks past keep that stay.
const keepNamesEvery = 24 * time.Hour

// keepEvery is the gap between two keep passes: a quarter of keep, and an hour at most.
func keepEvery(keep time.Duration) time.Duration { return min(keep/4, time.Hour) }

// passKeep removes each fork that the service stopped longer than WS_FORKS keep ago, whose stop
// found it clean and that holds no fork. It starts none, and runs as its pace says, as the loop turns
// far more often, and would repeat a failed removal each time.
func (s *Service) passKeep(ctx context.Context, pace *keepPace) {
	now := s.Now()
	if ctx.Err() != nil || now.Sub(pace.ran) < keepEvery(s.Limits().Keep) {
		return
	}
	pace.ran = now
	tree, err := s.reader.Tree(ctx)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		s.Log(fmt.Sprintf("fork: the keep pass does not read the forks: %v", err))
		return
	}
	var stay []string
	for _, name := range slices.Backward(tree.Forks()) {
		if n, _ := tree.Node(name); !s.pastKeep(n) {
			continue
		}
		if ctx.Err() != nil {
			return
		}
		why, err := s.keepOut(ctx, name)
		// A fork that fails, or that a create's room holds, keeps none after it from the pass.
		if err != nil {
			s.Log(fmt.Sprintf("fork: %s is past WS_FORKS keep, and its removal failed: %v", name, err))
		}
		if why != "" {
			stay = append(stay, fmt.Sprintf("fork: kept %s past WS_FORKS keep, as %s", name, why))
		}
	}
	if len(stay) == 0 || now.Sub(pace.named) < keepNamesEvery {
		return
	}
	pace.named = now
	for _, line := range stay {
		s.Log(line)
	}
}

// keepOut removes the fork where it still is past keep, clean and without forks of its own. It
// returns why a fork stays that holds work or is unchecked. One that holds forks waits for them to
// go, and the pass holds its own locks alone, so that commands in those forks go on.
func (s *Service) keepOut(ctx context.Context, name string) (why string, err error) {
	for _, unlock := range []func(){s.childLocks.Lock(name), s.forkLocks.Lock(name)} {
		defer unlock()
	}
	tree, err := s.reader.Tree(ctx)
	// The service may end during the wait for the locks or the read: no removal failed then.
	if ctx.Err() != nil {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	n, ok := tree.Node(name)
	if !ok || len(tree.Children(name)) > 0 || !s.pastKeep(n) {
		return "", nil
	}
	if g := kept(n); g.Unchecked {
		return "it is unchecked: " + g.Fault, nil
	} else if !g.Clean {
		return "it holds work", nil
	}
	// A removal cut by a restart would leave the fork's share.
	act, cancel := context.WithTimeout(context.WithoutCancel(ctx), idleActBound)
	defer cancel()
	if _, err := s.removeAll(act, []string{name}); err != nil {
		return "", err
	}
	s.Log(fmt.Sprintf("fork: removed %s, clean and stopped past WS_FORKS keep", name))
	return "", nil
}

// pastKeep reports whether the fork is stopped, and was stopped longer than WS_FORKS keep ago. A
// fork that the service never stopped counts from its birth. A keep of 0 or less, which the values
// refuse, keeps each fork.
func (s *Service) pastKeep(n Node) bool {
	since, keep := n.State.Stopped, s.Limits().Keep
	if since.IsZero() {
		since = n.State.Born
	}
	return keep > 0 && n.Status != "Running" && !since.IsZero() && s.Now().Sub(since) > keep
}
