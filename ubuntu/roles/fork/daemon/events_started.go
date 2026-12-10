package daemon

import (
	"context"
	"fmt"
)

// instanceStarted runs each part's InstanceStarted hook for the instance that Incus started, and
// logs what fails. Unlike Started, it runs for a listed guest, and for a start of the service's.
func (s *Service) instanceStarted(ctx context.Context, name string) {
	for _, p := range s.Parts {
		if p.InstanceStarted == nil {
			continue
		}
		if err := p.InstanceStarted(ctx, name); err != nil {
			s.Log(fmt.Sprintf("fork: %s, as %s started: %v", p.Name, name, err))
		}
	}
}
