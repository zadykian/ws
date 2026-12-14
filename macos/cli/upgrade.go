package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
)

// upgradeManagers are mise's managers of the casks and formulae, upgraded one at a time, so that no
// unit of ws's runs.
var upgradeManagers = []string{"brew", "brew-cask"}

func newUpgradeCmd(p enginecli.Env, server *string) *cobra.Command {
	return &cobra.Command{
		Use:   "upgrade",
		Short: "upgrade the casks and formulae that setup installed, as your user",
		Long: "It runs mise's packages upgrade in the envs " + appsEnvs + ", once for the formulae and once for " +
			"the casks, and prints mise's output. A cask may ask for a password, or quit its app to upgrade it. " +
			"mise's tools move by a pin's bump alone, with the next release.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if p.Euid == 0 {
				return errors.New("run it as yourself, not root")
			}
			if *server != "" {
				return errors.New("upgrade takes no --server")
			}
			// A failed formula keeps no cask back: each manager runs, and the first error returns.
			var first error
			for _, manager := range upgradeManagers {
				err := runMise(c.Context(), p.Machine, "-E", appsEnvs, "bootstrap", "packages", "upgrade",
					"--manager", manager, "--yes")
				if err != nil && first == nil {
					first = fmt.Errorf("mise's upgrade of %s failed: %w", manager, err)
				}
			}
			return first
		},
	}
}
