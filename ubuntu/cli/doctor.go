package cli

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/internal/setup"
	"github.com/zadykian/ws/ubuntu/fault"
)

// newDoctorCmd returns ws ubuntu host doctor, which runs the roles' checks by mise's doctor.
func newDoctorCmd(p enginecli.Env) *cobra.Command {
	c := &cobra.Command{
		Use:   "doctor",
		Short: "check that the running host works, as root, by the roles' checks",
		Long: "It runs mise doctor project in the host's tree, whose roles hold the checks, and exits with its " +
			"status: 1 where a check fails or times out. It changes nothing but the checks' files in " + fault.Dir +
			", which the host's bot reads, and asks no question of setup's plan.",
		Args: cobra.NoArgs,
	}
	asJSON := c.Flags().Bool("json", false, "print mise's report as JSON")
	c.RunE = func(c *cobra.Command, _ []string) error {
		if p.Euid != 0 {
			return errors.New("run it as root")
		}
		if err := ubuntu(p.Machine); err != nil {
			return err
		}
		out, code, err := doctorRun(c.Context(), p, *asJSON)
		if _, werr := c.OutOrStdout().Write(out); werr != nil {
			return werr
		}
		if err != nil {
			return err
		}
		if code != 0 {
			return engine.ExitStatus{Code: code}
		}
		return nil
	}
	return c
}

// doctorRun runs mise's doctor on the host's tree, and returns its standard output and its exit
// status. mise's standard error passes to ws's. err is a run that gave no status.
func doctorRun(ctx context.Context, env enginecli.Env, asJSON bool) (out []byte, code int, err error) {
	args := []string{"-C", hostSetup.dir(), "doctor", "project"}
	if asJSON {
		args = append(args, "--json")
	}
	out, err = env.Machine.RunShown(ctx, false, setup.MisePath, args...)
	var exit interface{ ExitCode() int }
	if errors.As(err, &exit) && exit.ExitCode() > 0 {
		return out, exit.ExitCode(), nil
	}
	return out, 0, err
}
