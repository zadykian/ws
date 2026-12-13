package cli

import (
	"context"
	"errors"
	"fmt"
	"os/signal"
	"path"
	"strings"
	"syscall"

	"filippo.io/age"
	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/macos/roles/secrets"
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
		Long: "Run it at a terminal with the Nano at hand, after the server's first boot, which it waits for. " +
			"Where known_hosts lacks the host's key, compare its fingerprint at the host's console. " +
			"The run is systemd's on the host, so a dropped link leaves it going.",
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
// secrets, and exits with that run's result.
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
	clone, err := secrets.OpenTree(ctx, m, p.Getenv, keyFile)
	if err != nil {
		return err
	}
	defer clone.Close(ctx)
	if err := fleetWaits(ctx, clone, "then enroll again"); err != nil {
		return err
	}
	id, err := secrets.OpenFleet(clone, macAge(c.ErrOrStderr()), keyFile)
	if err != nil {
		return err
	}
	keys := secrets.HostKeys{M: m, Getenv: p.Getenv, Out: c.OutOrStdout(), KeyFile: keyFile,
		Confirm: func(ctx context.Context, t secrets.Taking) error {
			return confirmAdd(ctx, c, p.Console.IsTerminal(), name, t)
		}}
	byHand, err := keys.Deploy(ctx, clone, hostname, deployKey)
	if err != nil {
		return err
	}
	// The fleet key starts the host's hourly fetch, which clones by the deploy key. So the key
	// comes once GitHub holds the deploy key, and a no to the question changes nothing on the host.
	if err := sealFleet(ctx, m, r, id); err != nil {
		return err
	}
	err = followFetch(c, m, r)
	if err == nil {
		err = addSigningKeys(c, m, r)
	}
	// The lines come after the run's long output, so that they stay in sight.
	for _, line := range byHand {
		_, _ = fmt.Fprintln(c.OutOrStdout(), line)
	}
	return err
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
		// The host is not up yet, or root holds no key, as after a failed import on a cloud VM.
		// The console reaches a host of the second.
		return fmt.Errorf("cannot read the first boot of %s by ssh: %w: enroll again once the host answers, else "+
			"read %s at its console, as root may hold no key", r.name, err, firstBootLog)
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

// fleetWaits refuses while a new fleet key waits to land: the host would open the values by a key
// that main may never take. then says how to go on.
func fleetWaits(ctx context.Context, c *secrets.Clone, then string) error {
	urls, err := c.OpenPulls(ctx, secrets.FleetTopic)
	if err != nil {
		return err
	}
	if len(urls) > 0 {
		return fmt.Errorf("a new fleet key waits in %s: merge or close it, %s", values.List(urls), then)
	}
	return nil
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
