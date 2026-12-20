package cli

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/ubuntu/roles/tailscale"
	"github.com/zadykian/ws/ubuntu/values"
)

func newTailscaleCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("tailscale", "the tailscale role's command, which its unit runs, and the doctor's check",
		tailscaleCheck(p),
		procedure("up", "join the host to the tailnet by the OAuth client's secret, and keep its settings",
			"In the run of the host's secrets task, it joins the host by "+tailscale.AuthKeyVar+" under "+
				tailnet.HostTag+", and without a key it leaves the node alone. The settings take no netfilter rule, "+
				"no DNS and no route of the tailnet's, and no auto-update. The host advertises its "+
				"slot's /24, WS_SLOT's, to the tailnet, WS_VPN_FLOORS where its VPN is on, and itself as an exit node.",
			func(_ context.Context, out effect.Out) ([]resource.Resource, error) {
				key := tailscale.AuthKeyFrom(p.TaskEnv(secretsTask))
				h, err := values.LoadHost(p.Machine, hostVars)
				if err != nil {
					return nil, err
				}
				return []resource.Resource{tailscale.Up{M: p.Machine, Out: out, AuthKey: key, Routes: routesOf(h)}}, nil
			}))
}

// routesOf are the prefixes that the host advertises to the tailnet, each once: its slot's /24,
// then the VPN's floors. FloorPrefixes gives them masked, and only where the VPN is on.
func routesOf(h values.Host) []string {
	routes := []string{h.Incus.HostSlot().Net().String()}
	for _, f := range h.Ikeward.FloorPrefixes() {
		if !slices.Contains(routes, f.String()) {
			routes = append(routes, f.String())
		}
	}
	return routes
}

// tailscaleCheck returns ws ubuntu host tailscale check, which the doctor's check tailnet runs.
func tailscaleCheck(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "fail where the node is down, or the tailnet serves not each of the host's routes and its exit node",
		Long: "It prints a line for each problem, and exits 1 where any stands. A host that no run of up joined " +
			"with a key, as CI's, passes with a note. It changes nothing.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			h, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return err
			}
			routes := routesOf(h)
			problems, checked, err := tailscale.Check(c.Context(), p.Machine, routes)
			if err != nil {
				return err
			}
			if !checked {
				_, err = fmt.Fprintln(c.OutOrStdout(), "tailscale: no run held an auth key, so the tailnet goes unchecked")
				return err
			}
			return verdict(c.OutOrStdout(), problems, "tailscale: the node is Running, and the tailnet serves "+strings.Join(routes, ", ")+" and the exit node")
		},
	}
}
