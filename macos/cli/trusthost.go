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

// trustHost makes sure that known_hosts holds the host's ed25519 key under host.NAME, which ssh's
// link to it rests on. Where it holds none, it scans the host at ssh's address, and records the key
// once the user says that the host's console prints the same fingerprint.
func trustHost(c *cobra.Command, p enginecli.Env, r reach) error {
	ctx, m, home, name := c.Context(), p.Machine, p.Getenv("HOME"), r.name
	if home == "" {
		return errors.New("HOME is not set")
	}
	if key, err := secrets.HostKey(ctx, m, home, r.ssh); err != nil || key != "" {
		return err
	}
	host, port, err := sshAddress(ctx, m, r.ssh)
	if err != nil {
		return err
	}
	key, err := secrets.ScanHostKey(ctx, m, host, port)
	if err != nil {
		return err
	}
	fingerprint, err := secrets.Fingerprint(ctx, m, key)
	if err != nil {
		return err
	}
	q := fmt.Sprintf("%s holds no host key of %s. The server at %s:%d offers the key\n\n    %s\n\n"+
		"At the server's console, ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub prints its own.\n"+
		"yes records the key, and any other answer changes nothing.\n"+
		"Does the console print the same fingerprint?", secrets.KnownHosts(home), name, host, port, fingerprint)
	what := "the host key of " + name
	if err := ask(ctx, c, p.Console.IsTerminal(), q, what, what+" is not the console's", "nothing changed"); err != nil {
		return err
	}
	if err := secrets.RecordHostKey(m, home, r.ssh, key); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(c.ErrOrStderr(), "recorded the host key of %s as %s in %s\n", name, r.ssh, secrets.KnownHosts(home))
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
