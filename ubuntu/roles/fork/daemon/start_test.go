package daemon

import (
	"sync"
	"testing"
)

// The service sets its state under its lock, so a reader beside its start is no race.
func TestStartIsNoRaceWithAReader(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a")
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				_ = h.svc.Limits()
			}
		}
	})
	h.run(t)
	close(stop)
	wg.Wait()
}
