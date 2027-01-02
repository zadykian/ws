package cli

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/macos/roles/secrets"
)

// trustHost makes sure that known_hosts holds the ed25519 key that the host offers at ssh's address,
// under host.NAME. It scans each time: a reinstalled host offers another key, and ssh's refusal of
// that one reads like a missing card. A host that gives no key keeps the one known_hosts holds, and a
// line says so, as a login that fails next may be a reinstalled host's.
func trustHost(c *cobra.Command, p enginecli.Env, r reach) error {
	ctx, m, home := c.Context(), p.Machine, p.Getenv("HOME")
	if home == "" {
		return errors.New("HOME is not set")
	}
	known, err := secrets.HostKey(ctx, m, home, r.ssh)
	if err != nil {
		return err
	}
	host, port, err := sshAddress(ctx, m, r.ssh)
	if err != nil {
		return err
	}
	key, err := secrets.ScanHostKey(ctx, m, host, port)
	switch {
	case err != nil && (known == "" || ctx.Err() != nil):
		return err
	case err != nil:
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "%v: enroll goes on with the host key of %s that %s holds. Where the login fails, "+
			"as after a reinstall, enroll again once %s answers the scan\n", err, r.name, secrets.KnownHosts(home), r.name)
		return nil
	case key == known:
		return nil
	}
	addr := fmt.Sprintf("%s:%d", host, port)
	if err := confirmHostKey(c, p, r, addr, known != "", key); err != nil {
		return err
	}
	return replaceHostKey(c, m, home, r, key)
}

// confirmHostKey asks whether key, which the server at addr offers, is the one that the console
// of r's host prints. changed says that known_hosts holds another key of the host.
func confirmHostKey(c *cobra.Command, p enginecli.Env, r reach, addr string, changed bool, key string) error {
	ctx, file := c.Context(), secrets.KnownHosts(p.Getenv("HOME"))
	fingerprint, err := secrets.Fingerprint(ctx, p.Machine, key)
	if err != nil {
		return err
	}
	holds := fmt.Sprintf("%s holds no host key of %s.", file, r.name)
	if changed {
		holds = fmt.Sprintf("The host key of %s is not the one that %s holds, as after a reinstall or a move.", r.name, file)
	}
	q := fmt.Sprintf("%s The server at %s offers the key\n\n    %s\n\n"+
		"At the server's console, ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub prints its own.\n"+
		"yes records the key, and drops the older keys of %s and of its guests, GUEST.%s.\n"+
		"Any other answer changes nothing.\n"+
		"Does the console print the same fingerprint?", holds, addr, fingerprint, r.ssh, r.name)
	what := "the host key of " + r.name
	return ask(ctx, c, p.Console.IsTerminal(), q, what, what+" is not the console's", "nothing changed")
}

// replaceHostKey records key as r's host's in home's known_hosts, in place of the host's older keys
// and its guests'. A new host key means a new system, whose guests are new too. A link stops enroll,
// as ssh would refuse the host until the maintainer edits the file.
func replaceHostKey(c *cobra.Command, m effect.Machine, home string, r reach, key string) error {
	byHand, err := secrets.Forget(c.Context(), m, home, r.name)
	if err != nil {
		return fmt.Errorf("%w: enroll again", err)
	}
	if byHand != "" {
		return fmt.Errorf("%s, append the line %s %s, then enroll again", byHand, r.ssh, key)
	}
	if err := secrets.RecordHostKey(m, home, r.ssh, key); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(c.ErrOrStderr(), "recorded the host key of %s as %s in %s\n", r.name, r.ssh, secrets.KnownHosts(home))
	return nil
}

// sshAddress is the host and port that ssh reaches name at, from ssh -G's lines.
func sshAddress(ctx context.Context, m effect.Machine, name string) (string, int, error) {
	out, err := m.Run(ctx, "ssh", "-G", name)
	if err != nil {
		return "", 0, fmt.Errorf("ssh -G cannot read the address of %s: %w", name, err)
	}
	var host string
	port := 0
	for line := range strings.Lines(string(out)) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch key {
		case "hostname":
			host = value
		case "port":
			if port, err = strconv.Atoi(value); err != nil {
				return "", 0, fmt.Errorf("ssh -G gives the port %q", value)
			}
		}
	}
	if host == "" || port == 0 {
		return "", 0, fmt.Errorf("ssh -G gives no hostname and port of %s", name)
	}
	return host, port, nil
}
