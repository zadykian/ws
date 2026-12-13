package cli

import (
	"errors"
	"net/netip"
	"strings"
	"time"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/roles/names"
	"github.com/zadykian/ws/ubuntu/values"
)

// namesWait bounds each query of the names check.
const namesWait = 3 * time.Second

func newNamesCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("names", "the names role's check, which the doctor runs", namesCheck(p))
}

// namesCheck returns ws ubuntu host names check, which the doctor's check names runs.
func namesCheck(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "fail where the host answers not its names under HOST.internal on its slot address",
		Long: "It asks ws-names.service at the host's address in its slot, as a device of the tailnet does, and " +
			"changes nothing. It wants that address for HOST.internal and a name under it, an empty answer to an " +
			"AAAA, and no address for github.com. It prints a line for each answer that differs, and exits 1 where any does.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			h, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return err
			}
			data, err := p.Machine.ReadFile("/etc/hostname")
			if err != nil {
				return err
			}
			host := strings.TrimSpace(string(data))
			if host == "" {
				return errors.New("/etc/hostname is empty: set the host's name with hostnamectl")
			}
			at := h.Incus.SlotAddress()
			problems := names.Check(c.Context(), host, at, netip.AddrPortFrom(at, 53), namesWait)
			return verdict(c.OutOrStdout(), problems, "names: the host answers "+host+".internal at "+at.String())
		},
	}
}
