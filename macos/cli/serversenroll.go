package cli

import (
	"context"
	"errors"
	"fmt"
	"os/signal"
	"path"
	"slices"
	"strings"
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

// fetchUnit runs the host's setup under the secrets. followLine starts it and shows its journal
// until it ends, and exits with its result. The run is systemd's, so a dropped link leaves it going.
const (
	fetchUnit  = "ws-secrets-fetch.service"
	followLine = `u=` + fetchUnit + `; t=$(date +%s); journalctl -f -o cat -u "$u" --since "@$t" & j=$!; ` +
		`systemctl start "$u"; s=$?; sleep 2; kill "$j"; exit "$s"`
)

// firstBootLog is where cloud-init keeps the first boot's output.
const firstBootLog = "/var/log/cloud-init-output.log"

// guestKeys holds a directory per guest on the host, with its signing key's sign.pub.
const guestKeys = "/var/lib/ws/keys/guests"

func newServersEnrollCmd(p enginecli.Env, server *string) *cobra.Command {
	return &cobra.Command{
		Use:   "enroll",
		Short: "send a server the fleet key, give GitHub its keys, and run its setup under the secrets",
		Long: "Run it at a terminal with the Nano at hand, after the first boot, which it waits for, and " +
			"with the tailnet's key in the secrets, else it fails. " +
			"Where known_hosts lacks the host's key, compare its fingerprint at the host's console. " +
			"The run is systemd's on the host, so a dropped link leaves it going, and once it passes " +
			"the Mac's bootstrap asks for sudo's password.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			// A Ctrl-C or a SIGTERM ends the context, not ws, so that enroll still removes its clone.
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			c.SetContext(ctx)
			return runEnroll(c, p, *server)
		},
	}
}

// runEnroll gives the server its fleet key and GitHub its deploy key, then runs its setup under the
// secrets. It fails where that run does, or where the run held no tailnet key. After a run that
// passed, the Mac's bootstrap updates ssh's config, and its failure is a line alone.
func runEnroll(c *cobra.Command, p enginecli.Env, server string) error {
	if p.Euid == 0 {
		return errors.New("run it as yourself, not root")
	}
	dir := values.ServersDir(p.Getenv, p.Pwd)
	name, err := values.Pick(p.Machine, dir, server)
	if err != nil {
		return err
	}
	keyFile, err := macKeyFile(p)
	if err != nil {
		return err
	}
	known, _ := values.ReadFleet(p.Machine, dir).Server(name)
	r, err := reachOf(known, "", 0)
	if err != nil {
		return err
	}
	ctx, m := c.Context(), p.Machine
	if err := trustHost(c, p, r); err != nil {
		return err
	}
	if err := firstBoot(c, m, r); err != nil {
		return err
	}
	hostname, err := hostnameOf(ctx, m, r)
	if err != nil {
		return err
	}
	deployKey, err := deployKeyOf(ctx, m, r)
	if err != nil {
		return err
	}
	change, err := secrets.OpenChange(ctx, m, p.Getenv, keyFile, "then enroll again")
	if err != nil {
		return err
	}
	defer change.Close(ctx)
	id, err := change.Fleet(macAge(c.ErrOrStderr()))
	if err != nil {
		return err
	}
	keys := secrets.HostKeys{M: m, Getenv: p.Getenv, Out: c.OutOrStdout(), KeyFile: keyFile,
		Confirm: func(ctx context.Context, t secrets.Taking) error {
			return confirmAdd(ctx, c, p.Console.IsTerminal(), name, t)
		}}
	byHand, err := keys.Deploy(ctx, change, hostname, deployKey)
	if err != nil {
		return err
	}
	// The fleet key starts the host's hourly fetch, which clones by the deploy key. So the key
	// comes once GitHub holds the deploy key, and a no to the question changes nothing on the host.
	if err := sealFleet(ctx, m, r, id); err != nil {
		return err
	}
	if err := followFetch(c, m, r); err != nil {
		printLines(c, byHand)
		return err
	}
	// Each read of the host comes before the Mac's bootstrap. After it ssh may take the tailnet, a path
	// with no connection open yet, whose login asks for a touch.
	err = addSigningKeys(c, m, r)
	off, readErr := partsOff(ctx, m, r)
	stayOff, offErr := reportOff(name, off)
	err = errors.Join(err, readErr, offErr)
	macErr := bootstrapMac(c, p, "run ws macos setup, which finishes it")
	// The lines come after both runs' long output, so that they stay in sight.
	printLines(c, slices.Concat(byHand, stayOff, []string{sshPath(ctx, m, name)}))
	if macErr != nil {
		printLines(c, []string{"the Mac's bootstrap failed: " + macErr.Error()})
	}
	return err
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

// addSigningKeys adds each guest's signing key that the maintainer's account lacks, so that its
// commits show verified. A guest with no key yet waits for the next enroll.
func addSigningKeys(c *cobra.Command, m effect.Machine, r reach) error {
	ctx := c.Context()
	out, err := m.Run(ctx, "ssh", r.command("test ! -d "+guestKeys+" || ls -1 "+guestKeys)...)
	if err != nil {
		return fmt.Errorf("cannot list the guests' keys of %s by ssh: %w", r.name, err)
	}
	guests := map[string]string{}
	for _, guest := range strings.Fields(string(out)) {
		if !secrets.GuestName.MatchString(guest) {
			continue
		}
		key, err := m.Run(ctx, "ssh", r.command("cat", path.Join(guestKeys, guest, "sign.pub"))...)
		var exit interface{ ExitCode() int }
		switch {
		case errors.As(err, &exit) && exit.ExitCode() == 1:
			continue
		case err != nil:
			return fmt.Errorf("cannot read the signing key of %s on %s by ssh: %w", guest, r.name, err)
		}
		guests[guest] = string(key)
	}
	added, err := secrets.AddSigningKeys(ctx, m, r.name, guests)
	for _, title := range added {
		_, _ = fmt.Fprintf(c.OutOrStdout(), "added the signing key %s\n", title)
	}
	return err
}

// firstBoot waits for the server's first boot to end, as cloud-init runs it. A boot that ended with
// warnings exits 2, and a host with no cloud-init 127: both go on.
func firstBoot(c *cobra.Command, m effect.Machine, r reach) error {
	_, _ = fmt.Fprintf(c.ErrOrStderr(), "waiting for the first boot of %s to end\n", r.name)
	_, err := m.Run(c.Context(), "ssh", r.command("cloud-init", "status", "--wait")...)
	var exit interface{ ExitCode() int }
	switch {
	case err == nil:
		return nil
	case c.Context().Err() != nil:
		return fmt.Errorf("enroll stopped waiting for the first boot of %s, which goes on there: enroll again once it ends",
			r.name)
	case !errors.As(err, &exit) || exit.ExitCode() == 255:
		// No card signed the login, the host is not up yet, or root there lacks the card's key. The
		// console reaches a host of the last.
		return fmt.Errorf("cannot log in to %s: %w: plug a card in, enroll again once it answers, "+
			"else read %s, and root's authorized_keys for the card's key, at its console",
			r.name, err, firstBootLog)
	case exit.ExitCode() == 2:
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "the first boot of %s ended with warnings: read %s there\n", r.name, firstBootLog)
		return nil
	case exit.ExitCode() == 127:
		return nil
	}
	// cloud-init keeps a failed boot's status until the next boot, so a mended host reboots first.
	return fmt.Errorf("the first boot of %s failed: read %s there, then run ws ubuntu host setup, reboot it and enroll again",
		r.name, firstBootLog)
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

// signingLater ends each error of the follow: the guests' signing keys follow a run that passed.
const signingLater = "adds the guests' signing keys"

// followFetch starts the host's run under the secrets, and shows its journal until it ends. ssh
// exits 255 where it lost the host, or never reached it, so the run may go on there.
func followFetch(c *cobra.Command, m effect.Machine, r reach) error {
	_, _ = fmt.Fprintf(c.ErrOrStderr(), "running the setup of %s under the secrets, which takes 20 to 40 minutes "+
		"on a new host\n", r.name)
	err := m.PassInput(c.Context(), nil, "ssh", r.command(followLine)...)
	var exit interface{ ExitCode() int }
	switch {
	case err == nil:
		return nil
	case c.Context().Err() != nil:
		return fmt.Errorf("the run goes on on %s: journalctl -fu %s there follows it, and an enroll once it ends %s",
			r.name, fetchUnit, signingLater)
	case errors.As(err, &exit) && exit.ExitCode() == 255:
		return fmt.Errorf("ssh lost %s, where the run may go on: journalctl -fu %s there follows it, and an enroll "+
			"once it ends %s", r.name, fetchUnit, signingLater)
	}
	return fmt.Errorf("the setup of %s under the secrets failed: %w: read journalctl -u %s there, and an enroll once "+
		"you mend it %s", r.name, err, fetchUnit, signingLater)
}
