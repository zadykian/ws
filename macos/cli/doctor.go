package cli

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/internal/setup"
	"github.com/zadykian/ws/macos/facts"
)

// newDoctorCmd returns ws macos doctor, which runs the roles' checks by mise's doctor.
func newDoctorCmd(p enginecli.Env, server *string) *cobra.Command {
	c := &cobra.Command{
		Use:   "doctor",
		Short: "check that the running Mac works, as yourself, by the roles' checks",
		Long: "It runs mise doctor project in the Mac's tree, whose roles hold the checks, and exits with its " +
			"status: 1 where a check fails or times out. It changes nothing and asks no sudo. Whether the Mac " +
			"differs from the tree is setup --plan's question.",
		Args: cobra.NoArgs,
	}
	asJSON := c.Flags().Bool("json", false, "print mise's report as JSON")
	c.RunE = func(c *cobra.Command, _ []string) error {
		if p.Euid == 0 {
			return errors.New("run it as yourself, not root")
		}
		if *server != "" {
			return errors.New("doctor takes no --server")
		}
		if err := macOnARM(c.Context(), p.Machine); err != nil {
			return err
		}
		args := []string{"-C", facts.RunDir, "doctor", "project"}
		if *asJSON {
			args = append(args, "--json")
		}
		out, err := p.Machine.RunShown(c.Context(), false, setup.MisePath, args...)
		if _, werr := c.OutOrStdout().Write(out); werr != nil {
			return werr
		}
		var exit interface{ ExitCode() int }
		if errors.As(err, &exit) && exit.ExitCode() > 0 {
			return engine.ExitStatus{Code: exit.ExitCode()}
		}
		return err
	}
	return c
}
