package cli

import (
	"context"
	"time"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/roles/incus"
	"github.com/zadykian/ws/ubuntu/roles/tunnel"
	"github.com/zadykian/ws/ubuntu/values"
)

// guestTunnels loads the host's values, with each guest resolved, and returns the tunnels that the
// host ends. It refuses a guest with no tunnel, and a slot or a port that two tunnels share.
func guestTunnels(p enginecli.Env) ([]values.GuestTunnel, error) {
	h, err := values.LoadHost(p.Machine, hostVars)
	if err != nil {
		return nil, err
	}
	return h.GuestTunnels()
}

// newTunnelGuestsCmd returns ws ubuntu host tunnel guests: the commands that end each guest's
// tunnel on the host, which the tunnel role's units run.
func newTunnelGuestsCmd(p enginecli.Env, u effect.Units) *cobra.Command {
	return enginecli.Group("guests", "end each guest's tunnel on the host",
		guestsCheck(p, u),
		guestsProcedure(p, "key", "make the key of each guest's interface where it is missing",
			"Each interface wgN, N the guest's slot, reads /etc/systemd/network/60-wgN.key, root:systemd-network 0640. "+
				"A run makes the missing keys, and prints each new public key.",
			func(out effect.Out, _ values.Host, t []values.GuestTunnel) []resource.Resource {
				return tunnel.GuestKeys(p.Machine, out, t)
			}),
		guestsProcedure(p, "links", "write each guest's interface, and make networkd create it with its key",
			"It writes 60-wgN.netdev and 60-wgN.network for each guest's slot, N, reloads networkd where a file or an "+
				"interface is due, deleting an interface of another key first, and waits up to 10 s for each new one.",
			func(out effect.Out, _ values.Host, t []values.GuestTunnel) []resource.Resource {
				return []resource.Resource{tunnel.Links{M: p.Machine, Out: out, Tunnels: t, Tries: 10, Pause: time.Second}}
			}),
		guestsProcedure(p, "forward", "send what arrives on each guest's interface to that guest",
			"A rule on wgN selects the table of slot N, whose route leads to the guest's address on the bridge, above an unreachable one. "+
				"Where the guest lists peers in WS_IKEWARD_FORWARD_FROM, the table throws each range of WS_IKEWARD_FLOORS to ikeward's rules. "+
				"The unit tunnel-forward.service runs it at boot, as the rule and the routes do not outlive a reboot, and at each start of Incus, which flushes the bridge.",
			func(_ effect.Out, h values.Host, t []values.GuestTunnel) []resource.Resource {
				return []resource.Resource{tunnel.Forward{M: p.Machine, Tunnels: t, Bridge: incus.BridgeName, Floors: h.Ikeward.FloorPrefixes()}}
			}),
		guestsProcedure(p, "ufw", "set the host's ufw rules of each guest's tunnel",
			"For each guest: its UDP port in, a route from wgN to the bridge, one out ikeward0 from each peer of "+
				"WS_IKEWARD_FORWARD_FROM, and a deny of any input on wgN, inserted first, "+
				"so that no service of the host's answers a peer, SSH included. ufw's own rules for ICMP and DHCP come "+
				"ahead of it. The port and route of a tunnel that no guest holds go, and its deny stays.",
			func(_ effect.Out, _ values.Host, t []values.GuestTunnel) []resource.Resource {
				return []resource.Resource{tunnel.Firewall{M: p.Machine, Tunnels: t, Bridge: incus.BridgeName}}
			}))
}

// guestsCheck returns ws ubuntu host tunnel guests check: the guard of the guests' tunnels.
func guestsCheck(p enginecli.Env, u effect.Units) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "refuse a clash of tunnels, a networkd that does not run, and a peer's key file that holds no key",
		Long: "It reads each guest's own values at /etc/ws/guests/NAME/values.yml. It fails where two tunnels share a slot " +
			"or a port, or where networkd does not run, or where a peer's /etc/wireguard/wgN/NAME.pub holds no WireGuard " +
			"public key. It names each peer whose file is missing, which the interface leaves out, and prints the public " +
			"key of each interface that has one. The tunnel role's guard runs it.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			t, err := guestTunnels(p)
			if err != nil {
				return err
			}
			return tunnel.GuestCheck(c.Context(), p.Machine, u, effect.NewTerminal(c.OutOrStdout()), t)
		},
	}
}

// guestsProcedure returns a command that settles the resources that build gives for the guests'
// tunnels, with --check.
func guestsProcedure(p enginecli.Env, use, short, long string, build func(effect.Out, values.Host, []values.GuestTunnel) []resource.Resource) *cobra.Command {
	return procedure(use, short, long, func(_ context.Context, out effect.Out) ([]resource.Resource, error) {
		h, err := values.LoadHost(p.Machine, hostVars)
		if err != nil {
			return nil, err
		}
		t, err := h.GuestTunnels()
		if err != nil {
			return nil, err
		}
		return build(out, h, t), nil
	})
}
