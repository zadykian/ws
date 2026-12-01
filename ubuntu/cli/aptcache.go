package cli

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/roles/aptcache"
)

// newAptCacheCmd returns ws ubuntu host apt-cache: the aptcache role's commands.
func newAptCacheCmd(p enginecli.Env) *cobra.Command {
	mirrors := &cobra.Command{
		Use:   "mirrors",
		Short: "print the mirrors that apt-cacher-ng fetches from, one URL a line",
		Long: "It prints the http mirrors of " + aptcache.SourcesFile + ", those of a mirror+file: source, and " +
			"Ubuntu's own archive for this machine's architecture. mise renders the cache's backends from it.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			urls, err := aptcache.Mirrors(p.Machine, runtime.GOARCH)
			for _, u := range urls {
				_, _ = fmt.Fprintln(c.OutOrStdout(), u)
			}
			return err
		},
	}
	return enginecli.Group("apt-cache", "the aptcache role's commands: apt-cacher-ng on the host", mirrors)
}
