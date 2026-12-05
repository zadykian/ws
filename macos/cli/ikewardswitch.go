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
func newIkewardOnCmd(p enginecli.Env, server *string) *cobra.Command {
	var force bool
	c := &cobra.Command{
		Use:   "on",
		Short: "turn ikeward's VPN on, where the server that holds its keys answers by no path",
		Long: "It runs sudo " + ikewardinstall.Binary + " status: where the VPN is on, it changes nothing, and any " +
			"status but on and off fails. The " +
			"guard then reads the tunnel daemon of the server whose file holds " + ikewardKeys + ", or the one " +
			"--server names. That server holds the profile's certificate too, so the guard refuses while it may " +
			"answer: at any tier but none, and while the daemon's first round is under way. Then sudo " +
			ikewardinstall.Binary + " on runs, which sets the floors that install gave ikeward. Where on fails, it runs " +
			"sudo " + ikewardinstall.Binary + " off, and fails with the error.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			// A Ctrl-C or a SIGTERM ends the context, not ws, so that a failed on still goes back.
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			s, err := ikewardServer(p, *server)
			if err != nil {
				return err
			}
			return ikeward.Switch{M: p.Machine, Out: c.OutOrStdout()}.On(ctx, s.Name, force)
		},
	}
	c.Flags().BoolVar(&force, "force", false, "pass the guard, where the server answers by a path that ikeward's "+
		"networks do not reach")
	return c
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
