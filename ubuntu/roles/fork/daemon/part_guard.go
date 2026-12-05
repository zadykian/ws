package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// guardPart keeps the guard's answer on the fork as it stops, so that a stopped fork's work reads
// with no boot. It stamps each start, which an answer must postdate to hold; an outside start that
// the events report stamps too.
func guardPart(s *Service) Part {
	starting := func(ctx context.Context, f Fork) error { return s.stamp(ctx, f.Name, KeyStarted) }
	// Past the boot a stamp that fails only logs, as the start that it marks went well.
	started := func(ctx context.Context, f Fork) error {
		if err := starting(ctx, f); err != nil {
			s.Log(fmt.Sprintf("fork: the start of %s is not stamped: %v", f.Name, err))
		}
		return nil
	}
	return Part{Name: "guard", Starting: starting, Started: started, Stopping: func(ctx context.Context, f Fork) error {
		if inRemovalOf(ctx) {
			return nil
		}
		s.keep(ctx, f.Name)
		return nil
	}}
}

// stamp writes the time now to the fork's key.
func (s *Service) stamp(ctx context.Context, name, key string) error {
	_, err := incus(ctx, s.M, editLimit, "config", "set", name, key+"="+s.Now().UTC().Format(time.RFC3339Nano))
	s.reader.Invalidate()
	return err
}

// keep checks the running fork and writes the answer to it. A fork that the check or the write
// fails keeps no clean answer, so it reads as unchecked; the stop goes on, and the journal says why.
func (s *Service) keep(ctx context.Context, name string) {
	g := unchecked(s.Now().UTC(), "the fork is gone from Incus")
	if tree, err := s.reader.Tree(ctx); err != nil {
		g = unchecked(g.At, err.Error())
	} else if n, ok := tree.Node(name); ok {
		g = s.check(ctx, n)
	}
	text, err := json.Marshal(g)
	if err == nil {
		_, err = incus(ctx, s.M, editLimit, "config", "set", name, KeyGuard+"="+string(text))
	}
	s.reader.Invalidate()
	if err != nil {
		s.Log(fmt.Sprintf("fork: the guard's answer of %s is not kept: %v", name, err))
	}
}

// removalKey marks a context of a removal, whose stop keeps no answer.
type removalKey struct{}

// inRemoval returns ctx marked as a removal's.
func inRemoval(ctx context.Context) context.Context {
	return context.WithValue(ctx, removalKey{}, true)
}

// inRemovalOf reports whether ctx is a removal's.
func inRemovalOf(ctx context.Context) bool { return ctx.Value(removalKey{}) != nil }
