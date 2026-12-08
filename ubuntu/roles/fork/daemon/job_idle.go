package daemon

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"
)

// idleClock holds when each fork that runs last started or ended a command. A fork that it lacks
// counts from the sweep that first finds it, so a restart of the service gives a full idle again.
type idleClock struct {
	mu   sync.Mutex
	last map[string]time.Time
}

// touch starts the fork's idle again at now.
func (c *idleClock) touch(name string, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last == nil {
		c.last = map[string]time.Time{}
	}
	c.last[name] = now
}

// since returns when the fork's idle began, and whether the clock holds it.
func (c *idleClock) since(name string) (time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	t, ok := c.last[name]
	return t, ok
}

// keepOnly drops each fork but those that run, as a stop or a removal ends a fork's idle.
func (c *idleClock) keepOnly(running []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	maps.DeleteFunc(c.last, func(name string, _ time.Time) bool { return !slices.Contains(running, name) })
}

// past reports whether the fork sat idle longer than idle at now. A fork new to the clock starts it.
func (c *idleClock) past(name string, now time.Time, idle time.Duration) bool {
	if last, ok := c.since(name); ok {
		return now.Sub(last) > idle
	}
	c.touch(name, now)
	return false
}

// sweepEvery is how often the sweep runs: four times an idle, between 5 seconds and a minute apart.
func sweepEvery(idle time.Duration) time.Duration {
	return min(max(idle/4, 5*time.Second), time.Minute)
}

// watchIdle sweeps the forks until ctx ends, the gap read from the limits each time.
func (s *Service) watchIdle(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(sweepEvery(s.Limits().Idle)):
		}
		s.sweep(ctx)
	}
}

// sweep stops each fork that ran no command for WS_FORKS idle, the deepest first. A clean fork with
// no forks of its own goes, as its stop would keep nothing. A fork that fails leaves the rest to it.
func (s *Service) sweep(ctx context.Context) {
	idle := s.Limits().Idle
	if idle <= 0 {
		return
	}
	s.reader.Invalidate()
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		s.Log(fmt.Sprintf("fork: the idle sweep does not read the forks: %v", err))
		return
	}
	var running []string
	for _, name := range slices.Backward(tree.Forks()) {
		if n, _ := tree.Node(name); n.Status == "Running" {
			running = append(running, name)
		}
	}
	s.idle.keepOnly(running)
	for _, name := range running {
		if ctx.Err() != nil {
			return
		}
		// A command that runs, a detached one too, starts the idle again, so that it counts from
		// the last. A failed count is left to idleOut, which logs it.
		if n, _ := tree.Node(name); s.Busy != nil {
			if busy, err := s.Busy(ctx, n); err == nil && busy {
				s.idle.touch(name, s.Now())
			}
		}
		if !s.idle.past(name, s.Now(), idle) {
			continue
		}
		if err := s.idleOut(ctx, name, idle); err != nil && !errors.Is(err, errNotFound) {
			s.Log(fmt.Sprintf("fork: %s sat idle, and its stop failed: %v", name, err))
		}
	}
}

// idleActBound bounds an idle fork's stop or removal, which outlives the service's end.
const idleActBound = 15 * time.Minute

// idleOut stops or removes the idle fork, where it still sits idle and runs no command. It holds
// the fork's own locks alone, as a fork with forks of its own is only stopped: their execs and
// creates go on. Its create lock keeps a child from being made before its removal.
func (s *Service) idleOut(ctx context.Context, name string, idle time.Duration) error {
	for _, l := range []*sync.Mutex{s.creating.parentLock(name), s.execs.forkLock(name)} {
		l.Lock()
		defer l.Unlock()
	}
	s.reader.Invalidate()
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		return err
	}
	n, ok := tree.Node(name)
	if !ok || n.Status != "Running" || !s.idle.past(name, s.Now(), idle) {
		return nil
	}
	// A Busy that fails counts as a command, as a stop would end one.
	if s.holds(ctx, s.Busy, n, true) {
		s.idle.touch(name, s.Now())
		return nil
	}
	clean := len(tree.Subtree(name)) == 0 && s.holds(ctx, s.Clean, n, false)
	// An exec that came during the guard's check, which may take minutes, waits on the fork's
	// lock, and would find its fork gone or stopped.
	if s.OpenExecs(name) > 0 {
		s.idle.touch(name, s.Now())
		return nil
	}
	// A stop or a removal cut by a restart would keep no stamp, or leave the fork's share.
	act, cancel := context.WithTimeout(context.WithoutCancel(ctx), idleActBound)
	defer cancel()
	if clean {
		if _, err := s.removeAll(act, []string{name}); err != nil {
			return err
		}
		s.Log(fmt.Sprintf("fork: removed %s, clean and idle past WS_FORKS idle", name))
		return nil
	}
	if err := s.Stop(act, nodeFork(n)); err != nil {
		return err
	}
	s.Log(fmt.Sprintf("fork: stopped %s, idle past WS_FORKS idle", name))
	return nil
}

// idlePart starts a fork's idle as it starts, so that a start gives it a full one.
func idlePart(s *Service) Part {
	return Part{Name: "idle", Started: func(_ context.Context, f Fork) error {
		s.idle.touch(f.Name, s.Now())
		return nil
	}}
}
