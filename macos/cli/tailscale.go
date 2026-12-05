package cli

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/macos/roles/tailscale"
)

// newTailscaleCmd returns ws macos tailscale, the commands of Tailscale's app.
func newTailscaleCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("tailscale", "the commands of Tailscale's app on the Mac", newTailscaleSetCmd(p))
}

// newTailscaleSetCmd returns ws macos tailscale set, which the unit state/tailscale runs.
func newTailscaleSetCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Procedure("set", "check Tailscale's login, and set its routes and DNS by its command line",
		"It reads the app's status and settings as the user. It fails unless the node is Running, as "+
			"the login is by hand. It sets --accept-routes and --accept-dns=false where either differs.",
		func(_ context.Context, _ effect.Out) ([]resource.Resource, error) {
			if p.Euid == 0 {
				return nil, errors.New("run it as yourself, not root: the app's command line is the user's")
			}
			return []resource.Resource{tailscale.App{M: p.Machine}}, nil
		})
}
