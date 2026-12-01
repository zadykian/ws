package cli

import (
	"context"
	"fmt"
	"runtime"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/aptcache"
)

// newAptCacheCmd returns ws ubuntu host apt-cache: the aptcache role's commands.
func newAptCacheCmd(p enginecli.Env, u effect.Units) *cobra.Command {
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
	auth := signozSteps(p, "auth", "write acng's admin password to "+aptcache.AuthFile+", once",
		"It draws the password where the file is missing, and keeps the one there, whatever it holds, "+
			"with root's owner, the group "+aptcache.Group+" and mode 640. It restarts acng after a change.",
		func(m effect.Machine, _ effect.Out) ([]step.Step, error) {
			return []step.Step{aptcache.Password(m, u)}, nil
		})
	guests := procedure("guests", "start each guest's apt cache socket",
		"It enables and starts "+aptcache.GuestSocket("GUEST")+" for each guest of WS_INCUS_GUESTS, in the guest's directory "+
			"of sockets. It stops and disables the socket and the proxy of a guest that the list lacks.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			_, names, err := hostGuests(p)
			if err != nil {
				return nil, err
			}
			return aptcache.Guests(p.Machine, u, names)
		})
	return enginecli.Group("apt-cache", "the aptcache role's commands: apt-cacher-ng on the host", mirrors, auth, guests)
}
