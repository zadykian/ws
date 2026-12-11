package cli

import (
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/macos/roles/ikeward"
)

func newIkewardOnCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "on",
		Short: "turn ikeward's VPN on",
		Long: "It asks sudo, and changes nothing where the VPN is on already. Where on fails, it turns the " +
			"VPN off again, and fails.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			// A Ctrl-C or a SIGTERM ends the context, not ws, so that a failed on still goes back.
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			return ikeward.Switch{M: p.Machine, Out: c.OutOrStdout()}.On(ctx)
		},
	}
}

func newIkewardOffCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "off",
		Short: "turn ikeward's VPN off",
		Long:  "It asks sudo, and removes ikeward's floors too. Where it fails, run it again.",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return ikeward.Switch{M: p.Machine, Out: c.OutOrStdout()}.Off(c.Context())
		},
	}
}

func newIkewardUninstallCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall",
		Short: "turn ikeward's VPN off, and take its profile off the Mac",
		Long: "It asks sudo where ikeward holds a profile, and changes nothing where it holds none. Where a " +
			"step fails, it stops: run it again. Run ws macos ikeward install to put the profile back.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return ikeward.Switch{M: p.Machine, Out: c.OutOrStdout()}.Uninstall(c.Context(), "ws macos ikeward uninstall")
		},
	}
}
