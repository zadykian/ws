package tailscale

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/tailnet"
)

// Check reads whether the node is up and the tailnet serves each of routes by it, and the node as
// an exit node. It returns false, and no problem, where Mark is missing: no run held the key, as in
// CI, so the node may stay out. Each route that the node advertises and the admin has not approved
// is a problem too, as is an exit node that the admin has not approved.
func Check(ctx context.Context, m effect.Machine, routes []string) (problems []string, checked bool, err error) {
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
		problems = append(problems, fmt.Sprintf("the node is %s, not %s", s.BackendState, tailnet.Running))
	}
	for _, route := range routes {
		if !slices.Contains(s.Self.PrimaryRoutes, route) {
			problems = append(problems, fmt.Sprintf("the tailnet serves no route %s: approve it in the admin console", route))
		}
	}
	if !s.Self.ExitNodeOption {
		problems = append(problems, "the tailnet serves the host as no exit node: approve it in the admin console")
	}
	return problems, true, nil
}
