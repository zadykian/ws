package tailscale

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/ubuntu/fault"
)

// Route is a prefix that the host advertises. Subject names it in a fault, as the prefix itself
// stays out of a message that passes a third party.
type Route struct{ Prefix, Subject string }

// Check reads whether the node is up and the tailnet serves each of routes by it, and the node as
// an exit node. It returns false, and no fault, where Mark is missing: no run held the key, as in
// CI, so the node may stay out. Each route that the node advertises and the admin has not approved
// is a fault too, as is an exit node that the admin has not approved.
func Check(ctx context.Context, m effect.Machine, routes []Route) (faults []fault.Fault, checked bool, err error) {
	if _, err := m.Stat(Mark); errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	} else if err != nil {
		return nil, false, err
	}
	out, runErr := m.Run(ctx, binary, "status", "--json")
	if runErr != nil {
		runErr = fmt.Errorf("tailscale status: %w", runErr)
	}
	s, err := tailnet.ParseStatus(out, runErr)
	if err != nil {
		return nil, true, err
	}
	if s.BackendState != tailnet.Running {
		faults = append(faults, fault.Fault{Subject: "node", Text: fmt.Sprintf("the node is %s, not %s", s.BackendState, tailnet.Running)})
	}
	for _, route := range routes {
		if !slices.Contains(s.Self.PrimaryRoutes, route.Prefix) {
			faults = append(faults, fault.Fault{Subject: route.Subject,
				Text: fmt.Sprintf("the tailnet serves no route %s: approve it in the admin console", route.Prefix)})
		}
	}
	if !s.Self.ExitNodeOption {
		faults = append(faults, fault.Fault{Subject: "exit node", Text: "the tailnet serves the host as no exit node: approve it in the admin console"})
	}
	return faults, true, nil
}
