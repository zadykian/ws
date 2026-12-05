package cli

import (
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/macos/roles/ikeward"
)

// newIkewardOnCmd returns ws macos ikeward on.
func newIkewardOnCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "on",
		Short: "turn ikeward's VPN on",
		Long: "It runs sudo " + ikewardinstall.Binary + " status: where the VPN is on, it changes nothing, and any " +
			"status but on and off fails. Then sudo " + ikewardinstall.Binary + " on runs, which sets the floors " +
			"that install gave ikeward. Where on fails, it runs sudo " + ikewardinstall.Binary + " off, and fails " +
			"with the error. It reads no values.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			// A Ctrl-C or a SIGTERM ends the context, not ws, so that a failed on still goes back.
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			return ikeward.Switch{M: p.Machine, Out: c.OutOrStdout()}.On(ctx)
		},
	}
}

// newIkewardOffCmd returns ws macos ikeward off.
func newIkewardOffCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "off",
		Short: "turn ikeward's VPN off",
		Long: "It runs sudo " + ikewardinstall.Binary + " off, which removes ikeward's floors too. It reads no " +
			"values, and runs whatever the state: where it fails, run it again.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return ikeward.Switch{M: p.Machine, Out: c.OutOrStdout()}.Off(c.Context())
		},
	}
}

// newIkewardUninstallCmd returns ws macos ikeward uninstall.
func newIkewardUninstallCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall",
		Short: "turn ikeward's VPN off, and take its profile off the Mac",
		Long: "Where " + ikeward.ConfDir + " and " + ikeward.RecordsDir + " are missing, ikeward holds no profile: " +
			"it changes nothing and asks no sudo. Otherwise it runs sudo " + ikewardinstall.Binary + " off, then sudo " +
			ikewardinstall.Binary + " uninstall, which removes its files. It reads no values: where a step fails, it " +
			"stops: run it again.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return ikeward.Switch{M: p.Machine, Out: c.OutOrStdout()}.Uninstall(c.Context(), "ws macos ikeward uninstall")
		},
	}
}
