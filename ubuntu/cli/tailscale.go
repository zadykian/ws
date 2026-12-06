package cli

import (
	"context"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/ubuntu/roles/tailscale"
	"github.com/zadykian/ws/ubuntu/values"
)

// newTailscaleCmd returns ws ubuntu host tailscale: the commands that the tailscale role's units run.
func newTailscaleCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("tailscale", "the tailscale role's command, which its unit runs",
		procedure("up", "join the host to the tailnet by the OAuth client's secret, and keep its settings",
			"It reads "+tailscale.AuthKeyVar+" in the run of the host's secrets task alone, which sets it. Without a key "+
				"it says so, and the node stays as it is. Where the node is logged out or holds no "+tailnet.HostTag+
				", it runs tailscale up with the key in a file under /run, which it removes after. Where the node is up "+
				"under the tag with other settings, it runs tailscale set. The settings are no netfilter rule, no DNS "+
				"and no route of the tailnet's, no auto-update, and no masquerade of the routes it serves. A host "+
				"with WS_SLOT advertises its slot's /24 to the tailnet.",
			func(_ context.Context, out effect.Out) ([]resource.Resource, error) {
				key, _ := tailscale.AuthKeyFrom(p.TaskEnv(secretsTask))
				h, err := values.LoadHost(p.Machine, hostVars)
				if err != nil {
					return nil, err
				}
				return []resource.Resource{tailscale.Up{M: p.Machine, Out: out, AuthKey: key, Routes: routesOf(h.Incus)}}, nil
			}))
}

// routesOf is the prefix that the host advertises to the tailnet, its slot's /24, and empty where
// the host has no slot.
func routesOf(in values.Incus) string {
	if _, ok := in.HostSlot(); !ok {
		return ""
	}
	return in.Subnet().String()
}
