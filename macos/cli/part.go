package cli

import (
	"context"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/macos/facts"
	"github.com/zadykian/ws/macos/roles/cable"
	"github.com/zadykian/ws/macos/values"
)

func newCableCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Procedure("cable", "give the cable's service its Manual Configuration of the Mac's end",
		"The service that a server's WS_CABLE_SERVICE names takes 10.77.0.2/30 with no router, through "+
			"sudo, where networksetup shows other settings. A service networksetup lacks, or one with a "+
			"router outside the cable's /30, as an uplink has, fails it.",
		func(_ context.Context, out effect.Out) ([]resource.Resource, error) {
			servers, err := serversOf(p)
			var rs []resource.Resource
			for _, s := range servers {
				if s.CableService != "" {
					rs = append(rs, cable.Cable{Conf: s.Conf, M: p.Machine, Out: out}.Part())
				}
			}
			return rs, err
		})
}

func serversOf(p enginecli.Env) ([]facts.Server, error) {
	return facts.Servers(p.Machine, values.ServersDir(p.Getenv, p.Pwd))
}
