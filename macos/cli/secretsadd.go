package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/values"
)

func newSecretsAddCmd(p enginecli.Env, server *string) *cobra.Command {
	var address string
	var port int
	c := &cobra.Command{
		Use:   "add NAME",
		Short: "make a host's secrets key the recipient of its profile in the secrets",
		Long: "Run it for a host whose values sit in a profile, fnox.HOSTNAME.toml, before ws macos servers enroll, " +
			"at a terminal with the Nano at hand. Compare at the host's console the fingerprint of its ssh host key, " +
			"where known_hosts lacks it, and the line of its secrets key that setup prints last. Where the " +
			"hostname's label holds another secrets key, add names what the old key loses, and asks first.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			// A Ctrl-C or a SIGTERM ends the context, not ws, so that add still removes its clone.
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			c.SetContext(ctx)
			return runSecretsAdd(c, p, *server, args[0], address, port)
		},
	}
	c.Flags().StringVar(&address, "address", "", "the server's address, where the Mac's ssh config names none yet")
	c.Flags().IntVar(&port, "port", 0, "the server's ssh port at --address, 22 where unset")
	return c
}

// runSecretsAdd adds the host key of the server called name to the secrets, and runs them there.
func runSecretsAdd(c *cobra.Command, p enginecli.Env, server, name, address string, port int) error {
	if p.Euid == 0 {
		return errors.New("run it as yourself, not root")
	}
	if server != "" {
		return errors.New("add takes the server's name alone")
	}
	if port < 0 || port > 65535 {
		return fmt.Errorf("--port %d is not a port", port)
	}
	dir := values.ServersDir(p.Getenv, p.Pwd)
	fleet := values.ReadFleet(p.Machine, dir)
	if err := knownServer(fleet, dir, name); err != nil {
		return err
	}
	keyFile, err := macKeyFile(p)
	if err != nil {
		return err
	}
	known, _ := fleet.Server(name)
	r, err := reachOf(known, address, port)
	if err != nil {
		return err
	}
	if err := trustHost(c, p, r); err != nil {
		return err
	}
	hostname, err := hostnameOf(c.Context(), p.Machine, r)
	if err != nil {
		return err
	}
	secretsKey, err := secretsKeyOf(c.Context(), p.Machine, r)
	if err != nil {
		return err
	}
	keys := secrets.HostKeys{M: p.Machine, Getenv: p.Getenv, Out: c.OutOrStdout(), KeyFile: keyFile,
		Confirm: func(ctx context.Context, t secrets.Taking) error {
			return confirmAdd(ctx, c, p.Console.IsTerminal(), name, t)
		}}
	if err := keys.Add(c.Context(), name, hostname, secretsKey); err != nil {
		return err
	}
	_, err = fmt.Fprintf(c.OutOrStdout(), "then run ws macos servers enroll --server %s, which runs the setup "+
		"under the secrets now, or wait an hour where the host holds the fleet key, as its timer runs it\n", name)
	return err
}

// macKeyFile is fnox's key file, which holds the Nano's stub. It refuses a Mac where secrets init
// never ran.
func macKeyFile(p enginecli.Env) (string, error) {
	keyFile, err := secrets.KeyFile(p.Getenv)
	if err != nil {
		return "", err
	}
	if _, err := p.Machine.Stat(keyFile); errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("no fnox key file %s: run ws macos secrets init first", keyFile)
	} else if err != nil {
		return "", fmt.Errorf("cannot stat fnox's key file %s: %w", keyFile, err)
	}
	return keyFile, nil
}

func knownServer(fleet values.Fleet, dir, name string) error {
	if !values.IsName(name) {
		return fmt.Errorf("%s is not a server's name: %s", name, values.NameForm)
	}
	if fleet.NamesErr != nil {
		return fleet.NamesErr
	}
	if _, ok := fleet.Server(name); !ok {
		return fmt.Errorf("no server named %s in %s, which holds %s", name, dir, values.List(fleet.Names()))
	}
	return nil
}

// sshTarget is ssh's arguments that reach host, a server's host.NAME: at address and port, where
// given, else as the Mac's ssh config says. An address takes port 22 where none is given, as the
// config's port is the router's public one.
func sshTarget(host, address string, port int) []string {
	var target []string
	if address != "" {
		target = append(target, "-o", "HostName="+address)
		port = cmp.Or(port, 22)
	}
	if port != 0 {
		target = append(target, "-o", "Port="+strconv.Itoa(port))
	}
	return append(target, host)
}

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
	host, port, err := sshAddress(ctx, m, r.target)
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
	if err := ask(ctx, c, p.Console.IsTerminal(), q, what, what+" is not the console's"); err != nil {
		return err
	}
	if err := secrets.RecordHostKey(m, home, r.ssh, key); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(c.ErrOrStderr(), "recorded the host key of %s as %s in %s\n", name, r.ssh, secrets.KnownHosts(home))
	return nil
}

// readLine reads a line of in, trimmed. ctx's end stops the wait, as a Ctrl-C reaches ws as ctx's
// end alone, and the read stays blocked past it until the process ends. It reads a byte at a time,
// so that the next question finds the next line.
func readLine(ctx context.Context, in io.Reader) (string, error) {
	type reply struct {
		line string
		err  error
	}
	read := make(chan reply, 1)
	go func() {
		var line []byte
		b := make([]byte, 1)
		for {
			n, err := in.Read(b)
			if n == 1 && b[0] == '\n' {
				break
			}
			line = append(line, b[:n]...)
			if errors.Is(err, io.EOF) && len(line) > 0 {
				break
			}
			if err != nil {
				read <- reply{"", err}
				return
			}
		}
		read <- reply{strings.TrimSpace(string(line)), nil}
	}()
	select {
	case r := <-read:
		return r.line, r.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// sshAddress is the host and port that ssh reaches target at, from ssh -G's lines, which hold the
// config's values under the options' own.
func sshAddress(ctx context.Context, m effect.Machine, target []string) (string, int, error) {
	out, err := m.Run(ctx, "ssh", append([]string{"-G"}, target...)...)
	if err != nil {
		return "", 0, fmt.Errorf("ssh -G cannot read the address of %s: %w", target[len(target)-1], err)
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
		return "", 0, fmt.Errorf("ssh -G gives no hostname and port of %s", target[len(target)-1])
	}
	return host, port, nil
}

// hostnameOf is the server's hostname, which names its profile, label and deploy key.
func hostnameOf(ctx context.Context, m effect.Machine, r reach) (string, error) {
	name := r.name
	out, err := m.Run(ctx, "ssh", r.command("hostname")...)
	if err != nil {
		return "", fmt.Errorf("cannot read the hostname of %s by ssh: %w: where ssh refuses a changed host key, "+
			"run ssh-keygen -R %s, then run the command again", name, err, r.ssh)
	}
	hostname := strings.TrimSpace(string(out))
	if err := secrets.CheckHostname(hostname); err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return hostname, nil
}
