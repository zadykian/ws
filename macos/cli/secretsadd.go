package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os/signal"
	"path"
	"strconv"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/agekey"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/values"
)

// hostSecretsRun runs the host's own ws, as root, in its setup with the secrets. Its task fetches
// the secrets repository on a first run, then seals the guests' values under the host's secrets key.
var hostSecretsRun = []string{"/usr/local/bin/ws", "ubuntu", "host", "setup", "--secrets"}

// newSecretsAddCmd returns ws macos secrets add.
func newSecretsAddCmd(p enginecli.Env, server *string) *cobra.Command {
	var address string
	var port int
	c := &cobra.Command{
		Use:   "add NAME",
		Short: "add a host's secrets key to the secrets, and run the host's setup with them there",
		Long: "NAME is a host, a cloud VM too: a guest has no file here, as its host keeps its secrets. ssh's link to " +
			"the host rests on its ed25519 host key in known_hosts. Where known_hosts holds none, add scans the " +
			"host, prints the key's fingerprint, and records the key once you say that the host's console prints " +
			"the same. Over that link it reads the host's hostname, its secrets key's recipient from " +
			agekey.SecretsKeyPub + " and its agent's deploy key from " + secrets.DeployPub + ", which the host's " +
			"setup makes: run ws ubuntu host setup there first. In a temporary clone of the secrets repository, " +
			"it makes the secrets key the hostname's recipient in fnox.toml and in fnox.HOSTNAME.toml, and encrypts " +
			"their values again, which asks for the Nano's PIN and a touch. Where the hostname's label does not " +
			"hold that secrets key yet, it first prints the label and the secrets key's line, which the host's setup prints " +
			"last, to compare at the console. Where the label holds another secrets key, or another label holds this " +
			"one, it names each label, the secrets key's fingerprint and the new values its host opens no more, and each " +
			"deploy key that goes, and changes them once you say yes. It asks at a terminal alone, and refuses " +
			"elsewhere. It keeps the deploy key as the repository's read-only deploy key, titled with the " +
			"hostname, and lands the change by a pull request once its checks pass. It then runs ws ubuntu host setup " +
			"--secrets on the host over ssh -t, which fetches the secrets and seals the guests' values. --address " +
			"and --port reach the host where the Mac's ssh config names none yet. Last, it prints each key of the secrets " +
			"that ties to no host: an ed25519 key that known_hosts lacks, a secrets key of no deploy key, or a deploy " +
			"key of no secrets key, to drop by hand where no server holds it now. " +
			"Each step changes nothing where it is done, so run it again where one fails.",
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
	c.Flags().IntVar(&port, "port", 0, "the server's ssh port at --address, where it is not 22")
	return c
}

// runSecretsAdd adds the host key of the server called name to the secrets, and runs them there.
func runSecretsAdd(c *cobra.Command, p enginecli.Env, server, name, address string, port int) error {
	if p.Euid == 0 {
		return errors.New("run it as yourself, not root: the Nano, fnox's key file and gh's login are yours")
	}
	if server != "" {
		return errors.New("add takes the server's name alone")
	}
	if port < 0 || port > 65535 {
		return fmt.Errorf("--port %d is not a port", port)
	}
	dir := values.Dir(p.Getenv, p.Pwd)
	fleet := values.ReadFleet(p.Machine, dir)
	if err := knownServer(fleet, dir, name); err != nil {
		return err
	}
	keyFile, err := secrets.KeyFile(p.Getenv)
	if err != nil {
		return err
	}
	if _, err := p.Machine.Stat(keyFile); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("no fnox key file %s: run ws macos secrets init first, which keeps the Nano's "+
			"stub there", keyFile)
	} else if err != nil {
		return fmt.Errorf("cannot stat fnox's key file %s: %w", keyFile, err)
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
	byHand, err := keys.Add(c.Context(), name, hostname, secretsKey)
	if err != nil {
		return err
	}
	again := strings.Join(append([]string{"ws macos secrets add"}, addFlags(name, address, port)...), " ")
	_, _ = fmt.Fprintf(c.OutOrStdout(), "running the setup with the secrets on %s, which takes 20 to 40 "+
		"minutes on a new host\n", name)
	run := append(append([]string{"-t"}, r.target...), hostSecretsRun...)
	if err = p.Machine.Pass(c.Context(), false, "ssh", run...); err != nil {
		err = fmt.Errorf("the run of the secrets on %s: %w: run %s again", name, err, again)
	}
	// The lines come after the run's long output, so that they stay in sight.
	for _, line := range byHand {
		_, _ = fmt.Fprintln(c.OutOrStdout(), line)
	}
	return err
}

// knownServer refuses a name that is no server of the Mac's.
func knownServer(fleet values.Fleet, dir, name string) error {
	if !values.IsName(name) {
		return fmt.Errorf("%s is not a server's name: %s", name, values.NameForm)
	}
	if fleet.NamesErr != nil {
		return fleet.NamesErr
	}
	if _, ok := fleet.Server(name); !ok {
		return fmt.Errorf("no server named %s in %s, which holds %s", name,
			path.Dir(path.Dir(values.ServerPath(dir, name))), values.List(fleet.Names()))
	}
	return nil
}

// sshTarget is ssh's arguments that reach the server name: at address and port, where given,
// else as the Mac's ssh config says.
func sshTarget(name, address string, port int) []string {
	var target []string
	if address != "" {
		target = append(target, "-o", "HostName="+address)
	}
	if port != 0 {
		target = append(target, "-o", "Port="+strconv.Itoa(port))
	}
	return append(target, name)
}

// addFlags are add's arguments for the server name at address and port, as a rerun takes them.
func addFlags(name, address string, port int) []string {
	args := []string{name}
	if address != "" {
		args = append(args, "--address", address)
	}
	if port != 0 {
		args = append(args, "--port", strconv.Itoa(port))
	}
	return args
}

// trustHost makes sure that known_hosts holds the host's ed25519 key under its name, which ssh's
// link to it rests on. Where it holds none, it scans the host at ssh's address, and records the key
// once the user says that the host's console prints the same fingerprint.
func trustHost(c *cobra.Command, p enginecli.Env, r reach) error {
	ctx, m, home, name := c.Context(), p.Machine, p.Getenv("HOME"), r.name
	if home == "" {
		return errors.New("HOME is not set: known_hosts has no place")
	}
	if key, err := secrets.HostKey(ctx, m, home, name); err != nil || key != "" {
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
		"Does the console print the same fingerprint?", secrets.KnownHosts(home), name, host, port, fingerprint)
	what := "the host key of " + name
	if err := ask(ctx, c, p.Console.IsTerminal(), q, what, what+" is not the console's"); err != nil {
		return err
	}
	if err := secrets.RecordHostKey(m, home, name, key); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(c.ErrOrStderr(), "recorded the host key of %s in %s\n", name, secrets.KnownHosts(home))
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
		return "", fmt.Errorf("cannot read the hostname of %s by ssh: %w: where ssh names another host key, as "+
			"after a rebuild, drop the old one by ssh-keygen -R %s, then run add again", name, err, r.ssh)
	}
	hostname := strings.TrimSpace(string(out))
	if err := secrets.CheckHostname(hostname); err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return hostname, nil
}
