package daemon

import (
	"context"
	"fmt"
	"time"
)

// guardPart stamps each start of a fork, which the answer that a stop kept must postdate to hold. An
// outside start that the events report stamps too.
func guardPart(s *Service) Part {
	starting := func(ctx context.Context, f Fork) error { return s.stamp(ctx, f.Name, KeyStarted) }
	// Past the boot a stamp that fails only logs, as the start that it marks went well.
	started := func(ctx context.Context, f Fork) error {
		if err := starting(ctx, f); err != nil {
			s.Log(fmt.Sprintf("fork: the start of %s is not stamped: %v", f.Name, err))
		}
		return nil
	}
	return Part{Name: "guard", Starting: starting, Started: started}
}

// stamp writes the time now to the fork's key.
func (s *Service) stamp(ctx context.Context, name, key string) error {
	_, err := incus(ctx, s.M, editLimit, "config", "set", name, key+"="+s.Now().UTC().Format(time.RFC3339Nano))
	return err
}
