// Package tailscale checks the login of Tailscale's app on the Mac, and sets the app by its
// command line. ws macos tailscale set runs it, as the unit state/tailscale does.
package tailscale

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/macos/internal/tscli"
)

// App is Tailscale's app, whose login is the user's by hand. Its plan fails where the node does
// not run, so that the first setup of a new Mac ends at the login, which the runbook gives.
type App struct{ M effect.Machine }

// Plan returns the change that sets the node's routes and DNS, or none where they are set. The
// node must accept the hosts' routes, and leave the Mac's DNS to the Mac: no ws command turns
// --accept-routes off. It fails where the app is missing, not running or logged out.
func (a App) Plan(ctx context.Context) ([]resource.Change, error) {
	if info, err := a.M.Stat(tscli.CLI); errors.Is(err, fs.ErrNotExist) || (err == nil && info.Mode&0o111 == 0) {
		return nil, fmt.Errorf("%s is missing: ws macos setup installs Tailscale's app", tscli.CLI)
	} else if err != nil {
		return nil, err
	}
	s, err := tscli.Status(ctx, a.M)
	if err != nil {
		return nil, fmt.Errorf("%w: open Tailscale from Applications, allow its extension and log in, as the "+
			"runbook's Tailscale section says", err)
	}
	if s.BackendState != tailnet.Running {
		return nil, fmt.Errorf("the node is %s, not Running: log in by hand, as the runbook's Tailscale "+
			"section says, then run ws macos setup again", s.BackendState)
	}
	p, err := tscli.ReadPrefs(ctx, a.M)
	if err != nil {
		return nil, err
	}
	if p.RouteAll && !p.CorpDNS {
		return nil, nil
	}
	return []resource.Change{set{a}}, nil
}

// set runs tailscale set for the two settings, which change no other.
type set struct{ a App }

func (set) String() string {
	return "would set Tailscale's --accept-routes and --accept-dns=false"
}

func (s set) Apply(ctx context.Context) error {
	return tscli.Set(ctx, s.a.M, "--accept-routes=true", "--accept-dns=false")
}
