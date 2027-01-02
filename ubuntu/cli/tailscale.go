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
	"github.com/zadykian/ws/ubuntu/fault"
	"github.com/zadykian/ws/ubuntu/roles/tailscale"
	"github.com/zadykian/ws/ubuntu/values"
)

func newTailscaleCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("tailscale", "the tailscale role's command, which its unit runs, and the doctor's check",
		tailscaleCheck(p),
		procedure("up", "join the host to the tailnet by the OAuth client's secret, and keep its settings",
			"In the run of the host's secrets task, it joins the host by "+tailnet.AuthKeyVar+" under "+
				tailnet.HostTag+", and without a key it leaves the node alone. The settings take no netfilter rule, "+
				"no DNS and no route of the tailnet's, and no auto-update. The host advertises its "+
				"slot's /21, WS_SLOT's, to the tailnet, WS_VPN_FLOORS where its VPN is on, and itself as an exit node.",
			func(_ context.Context, out effect.Out) ([]resource.Resource, error) {
				key := tailscale.AuthKeyFrom(p.TaskEnv(secretsTask))
				h, err := values.LoadHost(p.Machine, hostVars)
				if err != nil {
					return nil, err
				}
				return []resource.Resource{tailscale.Up{M: p.Machine, Out: out, AuthKey: key, Routes: prefixes(routesOf(h))}}, nil
			}))
}

// routesOf are the prefixes that the host advertises to the tailnet, each once: its slot's /21,
// then the VPN's floors, masked, where the VPN is on. A floor's subject holds its place in
// WS_VPN_FLOORS.
func routesOf(h values.Host) []tailscale.Route {
	routes := []tailscale.Route{{Prefix: h.Incus.HostSlot().Net().String(), Subject: "subnet"}}
	for i, f := range h.Ikeward.FloorPrefixes() {
		if !slices.Contains(prefixes(routes), f.String()) {
			routes = append(routes, tailscale.Route{Prefix: f.String(), Subject: fmt.Sprintf("VPN floor %d", i+1)})
		}
	}
	return routes
}

func prefixes(routes []tailscale.Route) []string {
	var texts []string
	for _, r := range routes {
		texts = append(texts, r.Prefix)
	}
	return texts
}

// tailscaleCheck returns ws ubuntu host tailscale check, which the doctor's check tailnet runs.
func tailscaleCheck(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "fail where the node is down, or the tailnet serves not each of the host's routes and its exit node",
		Long: "It prints a line for each problem, and exits 1 where any stands. A host that no run of up joined " +
			"with a key, as CI's, passes with a note. As root it writes what failed to " + fault.Dir + ", and changes nothing else.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			h, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return err
			}
			routes := routesOf(h)
			faults, checked, err := tailscale.Check(c.Context(), p.Machine, routes)
			if err != nil {
				return err
			}
			if !checked {
				_, err = fmt.Fprintln(c.OutOrStdout(), "tailscale: no run held an auth key, so the tailnet goes unchecked")
				return err
			}
			return report(c, p, "tailnet", faults, nil, "tailscale: the node is Running, and the tailnet serves "+strings.Join(prefixes(routes), ", ")+" and the exit node")
		},
	}
}
