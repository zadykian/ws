package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/roles/nvidia"
)

// nvidiaReboot is the unit that names the driver's module and package, under the driver's own when.
const nvidiaReboot = "state/nvidia-reboot"

// newNvidiaCmd returns ws ubuntu host nvidia, the read that the nvidia role's check of the doctor
// runs (ubuntu/roles/nvidia/README.md).
func newNvidiaCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("nvidia", "read the host's NVIDIA driver", newNvidiaCheckCmd(p))
}

func newNvidiaCheckCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "fail where nvidia-smi fails, or the driver is not loaded or waits for its reboot",
		Long: "It prints why the driver does not work, and exits 1. The causes are an nvidia-smi that fails or " +
			"gives no answer in 20 seconds, a module that is not loaded, and a new driver that waits for its reboot. " +
			"A host that takes no driver passes with a note.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			side := hostSide(hostVars)
			units, err := enginecli.Units(c, p, side)
			if err != nil {
				return err
			}
			driver, err := kind.RebootOf(units, nvidiaReboot)
			if err != nil {
				return err
			}
			off, err := kind.Off(c.Context(), p.Machine, side.Name, driver.When)
			if err != nil {
				return err
			}
			if off != "" {
				return offNote(c.OutOrStdout(), "nvidia", off)
			}
			why, err := nvidia.Check(c.Context(), p.Machine, driver)
			if err != nil {
				return err
			}
			var problems []string
			if why != "" {
				problems = []string{why}
			}
			return verdict(c.OutOrStdout(), problems, "nvidia: nvidia-smi reads the card")
		},
	}
}

// offNote prints why the role's units are off on the machine, in the words of a setup's run.
func offNote(w io.Writer, role, off string) error {
	_, err := fmt.Fprintf(w, "%s: off on this machine, as %s\n", role, off)
	return err
}
