package cli

import (
	"context"
	"errors"
	"fmt"
	"os/signal"
	"slices"
	"syscall"

	"filippo.io/age"
	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/sshcfg"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/tailscale"
	"github.com/zadykian/ws/macos/values"
)

// fleetCommand seals the fleet key that its standard input holds, on the host.
var fleetCommand = []string{"/usr/local/bin/ws", "ubuntu", "host", "secrets-key", "fleet"}

func newServersEnrollCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "enroll NAME",
		Short: "set a new server up, send it the fleet key, give GitHub its keys, and run its setup under the secrets",
		Long: "It needs a terminal, the Nano at hand and the tailnet's key in the secrets, waits for the first boot, and " +
			"then runs two setups. " +
			"Each runs in a unit of the host's, which outlives a dropped link, and another enroll joins it. " +
			"It may ask about the host's key first, the old deploy key after the first setup, sudo's password after the " +
			"second, and the old signing keys last.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			// A Ctrl-C or a SIGTERM ends the context, not ws, so that enroll still removes its clone.
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			c.SetContext(ctx)
			return runEnroll(c, p, args[0])
		},
	}
}

// runEnroll runs the first setup of the server called name where it had none. It then gives it the fleet
// key and GitHub its deploy key, and runs its setup under the secrets. It fails where a run does, or held
// no tailnet key. The Mac's bootstrap then updates ssh's config, and its failure is a line alone.
func runEnroll(c *cobra.Command, p enginecli.Env, name string) error {
	if p.Euid == 0 {
		return errors.New("run it as yourself, not root")
	}
	server, err := values.ReadFleet(p.Machine, values.ServersDir(p.Getenv, p.Pwd)).Lookup(name)
	if err != nil {
		return err
	}
	keyFile, err := macKeyFile(p)
	if err != nil {
		return err
	}
	r, err := reachOf(server)
	if err != nil {
		return err
	}
	ctx, m := c.Context(), p.Machine
	if err := trustHost(c, p, r); err != nil {
		return err
	}
	// The Nano's touch comes before the long waits, while somebody is there.
	change, err := secrets.OpenChange(ctx, m, p.Getenv, keyFile, "then enroll again")
	if err != nil {
		return err
	}
	defer change.Close(ctx)
	id, err := change.Fleet(macAge(c.ErrOrStderr()))
	if err != nil {
		return err
	}
	if err := firstBoot(c, m, r); err != nil {
		return err
	}
	// The first setup writes the hostname into its roles' files, so a wrong one stops enroll before it.
	if err := checkHostname(ctx, m, r); err != nil {
		return err
	}
	if err := firstSetup(c, m, r); err != nil {
		return err
	}
	deployKey, err := deployKeyOf(ctx, m, r)
	if err != nil {
		return err
	}
	keys := secrets.HostKeys{M: m, Getenv: p.Getenv, Out: c.OutOrStdout(), KeyFile: keyFile,
		Confirm: func(ctx context.Context, t secrets.Taking) error {
			return confirmDeploy(ctx, c, p.Console.IsTerminal(), name, t)
		}}
	if err := keys.Deploy(ctx, change, name, deployKey); err != nil {
		return err
	}
	// The fleet key starts the host's hourly fetch, which clones by the deploy key. So the key
	// comes once GitHub holds the deploy key, and after a no to the question the host gets none.
	if err := sealFleet(ctx, m, r, id); err != nil {
		return err
	}
	if err := follow(c, m, r, fetchRun); err != nil {
		return err
	}
	// Each read of the host comes before the Mac's bootstrap. After it ssh may take the tailnet, a path
	// with no connection open yet, whose login asks for a touch.
	guests, signErr := addSigningKeys(c, m, r)
	off, readErr := partsOff(ctx, m, r)
	stayOff, offErr := reportOff(name, off)
	macErr := bootstrapMac(c, p, "run ws macos setup, which finishes it")
	// The old keys go last, as GitHub then holds each present one. An error may leave guests partial.
	var byHand []string
	if signErr == nil {
		byHand, signErr = dropOldSigningKeys(c, p, name, guests)
	}
	// The lines come after both runs' long output, so that they stay in sight.
	printLines(c, slices.Concat(stayOff, byHand, []string{sshPath(ctx, m, name)}))
	if macErr != nil {
		printLines(c, []string{"the Mac's bootstrap failed: " + macErr.Error()})
	}
	return errors.Join(signErr, readErr, offErr)
}

// sshPath says how the Mac's ssh reaches the host of the server name now. A failed bootstrap leaves
// ssh's old config, so an address there counts only where the app lists no other for the host.
func sshPath(ctx context.Context, m effect.Machine, name string) string {
	host := sshcfg.HostOf(name)
	config, _ := m.ReadFile(sshcfg.File)
	tried := sshcfg.TailnetOf(string(config), name)
	// A Ctrl-C at the bootstrap's sudo ends ctx, under which the app would list no node.
	node, listed := tailscale.Read(context.WithoutCancel(ctx), m).Host(name)
	switch {
	case listed && node.Addr != tried:
		return fmt.Sprintf("ssh %s has the public path alone, as ssh's config lacks the host's address on the tailnet: "+
			"run ws macos setup, which writes it", host)
	case tried.IsValid():
		return fmt.Sprintf("ssh %s tries the tailnet first, then the public path", host)
	}
	return fmt.Sprintf("the Mac's tailnet lists no node %s, so ssh %s has the public path alone: run ws macos setup once "+
		"Tailscale's app on the Mac lists it", name, host)
}

func printLines(c *cobra.Command, lines []string) {
	for _, line := range lines {
		_, _ = fmt.Fprintln(c.OutOrStdout(), line)
	}
}

// sealFleet sends the host ids, one a line, on the standard input of its fleet command, which seals
// them as sent. No identity enters an argument or an error.
func sealFleet(ctx context.Context, m effect.Machine, r reach, ids ...*age.X25519Identity) error {
	var lines []byte
	for _, id := range ids {
		lines = append(lines, id.String()+"\n"...)
	}
	defer clear(lines)
	if _, err := m.RunInput(ctx, lines, "ssh", r.command(fleetCommand...)...); err != nil {
		return fmt.Errorf("cannot seal the fleet key on %s: %w", r.name, err)
	}
	return nil
}
