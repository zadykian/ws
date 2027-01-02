package cli

import (
	"errors"
	"fmt"
	"os/signal"
	"path"
	"syscall"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/internal/etcws"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/values"
)

func newRemoveCmd(p enginecli.Env) *cobra.Command {
	var skip bool
	c := &cobra.Command{
		Use:   "remove NAME",
		Short: "remove a server from the Mac",
		Long: "It gives the fleet a new key, sent to each server left, which asks the Nano, and deletes the deploy key " +
			"of NAME's host. Then it ends each ssh session open on NAME, and deletes the Mac's files of NAME. " +
			"The argument is the consent: it asks nothing, and refuses the Mac's last server.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			// A Ctrl-C or a SIGTERM ends the context, not ws, so that remove still removes its clone.
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			c.SetContext(ctx)
			return runRemove(c, p, args[0], skip)
		},
	}
	c.Flags().BoolVar(&skip, "skip-secrets", false, "leave the secrets as they are, and print what to do by hand")
	return c
}

// runRemove drops the server called name from the Mac's files. Where skip is false,
// it gives the fleet a new key and deletes the host's deploy key first. It ends the Mac's open
// connections to the server.
func runRemove(c *cobra.Command, p enginecli.Env, name string, skip bool) error {
	if p.Euid == 0 {
		return errors.New("run it as yourself, not root")
	}
	dir := values.ServersDir(p.Getenv, p.Pwd)
	fleet := values.ReadFleet(p.Machine, dir)
	if _, err := fleet.Lookup(name); err != nil {
		return err
	}
	// With no server left, the bootstrap would take the Mac for a stray WS_SERVERS.
	if len(fleet.Servers) == 1 {
		return fmt.Errorf("%s is the Mac's one server, which remove leaves", name)
	}
	// The units below skip a server whose file ws refuses, so such a file stops the removal before
	// it starts. NAME's own file is out of the count: a clash with it ends with the removal.
	stays := fleet.Without(name)
	if err := stays.Refused(); err != nil {
		return err
	}
	// The secrets go first, then the host. A failure of either leaves the server whole, and remove runs
	// again.
	byHand, err := dropSecrets(c, p, name, skip, stays)
	// Each way out from here prints the lines by hand, last, as the bootstrap's output is long. The
	// servers that took no new key stay without the secrets even where a later step fails.
	defer func() {
		for _, line := range byHand {
			_, _ = fmt.Fprintln(c.OutOrStdout(), line)
		}
	}()
	if err != nil {
		return fmt.Errorf("%w: %s stays on the Mac: run remove again", err, name)
	}
	// known_hosts names the guests, and ssh's config the connections, so both are still whole here.
	secrets.EndConnections(c.Context(), p.Machine, p.Getenv("HOME"), name)
	known, err := secrets.Forget(c.Context(), p.Machine, p.Getenv("HOME"), name)
	if err != nil {
		return fmt.Errorf("%w: %s stays on the Mac: run remove again", err, name)
	}
	if known != "" {
		byHand = append(byHand, "By hand: "+known)
	}
	files := path.Dir(values.ServerPath(dir, name))
	rm := p.Machine.Run
	if etcws.Holds(files) {
		rm = p.Machine.RunRoot
	}
	if _, err := rm(c.Context(), "rm", "-rf", files); err != nil {
		return fmt.Errorf("cannot remove the files of %s: %w: run remove again", name, err)
	}
	if _, err := fmt.Fprintf(c.OutOrStdout(), "removed %s\n", name); err != nil {
		return err
	}
	// The bootstrap takes the rest off: ssh's unit takes the host.
	byHand = append(byHand, nodeAndRecordByHand(name))
	return bootstrapMac(c, p, "run ws macos setup, which takes "+name+"'s host off")
}

// nodeAndRecordByHand is the line by hand for name's node of the tailnet and the public record that
// its host wrote, which no command of ws deletes. A host that runs on may write the record again.
func nodeAndRecordByHand(name string) string {
	return fmt.Sprintf("By hand: once %s is off, delete its node on the Machines page of Tailscale's console and, "+
		"where no host takes the name again, its public record *.%s at Cloudflare: "+
		"see ubuntu/roles/caddy/README.md#the-record", name, name)
}
