package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/crypto/ssh"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/check"
	"github.com/zadykian/ws/internal/autoinstall"
	"github.com/zadykian/ws/internal/slot"
	"github.com/zadykian/ws/macos/internal/seward"
	"github.com/zadykian/ws/macos/values"
)

// serverFlags are servers add's flags: the installer's volume, or a cloud VM's way and pool.
type serverFlags struct {
	volume, target, address, port, poolSource string
	rewrite                                   bool
}

func newAddCmd(p enginecli.Env, server *string) *cobra.Command {
	var f serverFlags
	c := &cobra.Command{
		Use:   "add NAME",
		Short: "add a server to the Mac, with the answers that set up its host at the first boot",
		Long: "It writes NAME's file on the Mac at the smallest free slot, then the answers: user-data on " +
			"--volume, or a cloud-config on stdout with --target cloud. They hold root's console password hash " +
			"and no secret. Then it runs the Mac's bootstrap, so that ssh reaches the host as host.NAME, and " +
			"ws macos servers enroll gives the host its secrets once it has booted.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return runAdd(c, p, *server, args[0], f)
		},
	}
	c.Flags().StringVar(&f.volume, "volume", "", "the mounted volume, FAT and labelled CIDATA, that the installer reads")
	c.Flags().StringVar(&f.target, "target", "lan", "lan, a machine that the installer sets up, or cloud, a VM")
	c.Flags().StringVar(&f.address, "address", "", "a cloud VM's name or address, which the provider reserves")
	c.Flags().StringVar(&f.port, "port", "", "a cloud VM's SSH port, 22 where unset")
	c.Flags().StringVar(&f.poolSource, "pool-source", "", "a cloud VM's device that its pool takes whole")
	c.Flags().BoolVar(&f.rewrite, "rewrite", false, "write the answers again for a server of the Mac's, at its slot")
	return c
}

// runAdd writes the server called name's answers and its file on the Mac, once every refusal has
// passed, and then runs the Mac's bootstrap.
func runAdd(c *cobra.Command, p enginecli.Env, server, name string, f serverFlags) error {
	if err := addRefusal(p, server, name, &f); err != nil {
		return err
	}
	if !f.cloud() {
		if err := cidata(c.Context(), p.Machine, f.volume); err != nil {
			return err
		}
	}
	release, err := autoinstall.ReleaseOf(p.Version, p.InstallSum)
	if err != nil {
		return err
	}
	dir := values.ServersDir(p.Getenv, p.Pwd)
	fleet := values.ReadFleet(p.Machine, dir)
	s, kept, err := addSlot(fleet, name, f, dir)
	if err != nil {
		return err
	}
	mac := serverValues(s, f) + kept
	if err := fleet.Admits(dir, name, mac); err != nil {
		return err
	}
	fingerprint, err := macKey(p)
	if err != nil {
		return err
	}
	hash, err := askPassword(c, p)
	if err != nil {
		return err
	}
	a := autoinstall.Answers{Hostname: name, PasswordHash: hash, Values: hostValues(fingerprint, s, f.poolSource)}
	if f.cloud() {
		return addCloud(c, p, dir, name, mac, droppedCable(fleet, name, f), release, a)
	}
	data, err := autoinstall.UserData(release, a)
	if err != nil {
		return err
	}
	for file, content := range map[string][]byte{"user-data": data, "meta-data": nil} {
		if err := p.Machine.WriteFile(path.Join(f.volume, file), content, 0o644); err != nil {
			return fmt.Errorf("cannot write the installer's %s: %w", file, err)
		}
	}
	if err := writeServer(c, p, dir, name, mac); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(c.OutOrStdout(), "wrote %s's answers to %s, at slot %d: boot the installer with "+
		"them, then run ws macos servers enroll --server %s\n", name, f.volume, s, name); err != nil {
		return err
	}
	return bootstrapMac(c, p, "run it again to write ssh's config for "+name)
}

// addCloud writes the Mac's file of a cloud VM, and its cloud-config on stdout alone. The
// bootstrap's output goes to stderr, so that the person may pipe the config. cable names the
// service that a rewrite takes off the file.
func addCloud(c *cobra.Command, p enginecli.Env, dir, name, mac, cable string, r autoinstall.Release,
	a autoinstall.Answers) error {
	data, err := autoinstall.CloudConfig(r, a)
	if err != nil {
		return err
	}
	if err := writeServer(c, p, dir, name, mac); err != nil {
		return err
	}
	if cable != "" {
		defer func() { _, _ = fmt.Fprintln(c.ErrOrStderr(), cableByHand(cable)) }()
	}
	if _, err := c.OutOrStdout().Write(data); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(c.ErrOrStderr(), "wrote %s's cloud-config to stdout: paste it into the provider's "+
		"form, then run ws macos servers enroll --server %s once the VM has booted\n", name, name); err != nil {
		return err
	}
	return bootstrapMac(c, p, "run it again to write ssh's config for "+name)
}

func (f serverFlags) cloud() bool { return f.target == "cloud" }

// addRefusal refuses the user, the name and the flags, before ws reads anything. It sets a cloud
// VM's port to 22 where none is given.
func addRefusal(p enginecli.Env, server, name string, f *serverFlags) error {
	switch {
	case p.Euid == 0:
		return errors.New("run it as yourself, not root")
	case server != "":
		return errors.New("servers add takes the server's name alone, not --server")
	case !values.IsName(name):
		return fmt.Errorf("%s is not a server's name: %s", name, values.NameForm)
	case f.target != "lan" && f.target != "cloud":
		return fmt.Errorf("--target %s is not lan or cloud", f.target)
	case f.cloud() && f.address == "":
		return errors.New("--target cloud needs --address, the VM's name or address")
	case f.cloud() && f.volume != "":
		return errors.New("--volume is the installer's, and a cloud VM takes the cloud-config on stdout: drop it")
	case !f.cloud() && (f.address != "" || f.port != "" || f.poolSource != ""):
		return errors.New("--address, --port and --pool-source are a cloud VM's: pass --target cloud")
	case !f.cloud() && f.volume == "":
		return errors.New("servers add needs --volume, the installer's volume, or --target cloud")
	}
	if !f.cloud() {
		return nil
	}
	if f.port == "" {
		f.port = values.CloudSSHPort
	}
	switch {
	case !check.Name(f.address):
		return fmt.Errorf("--address %s is not a host name or an IPv4 address", f.address)
	case !check.Port(f.port):
		return fmt.Errorf("--port %s is not a port, 1 to 65535", f.port)
	case f.poolSource != "" && (!strings.HasPrefix(f.poolSource, "/dev/") ||
		strings.ContainsFunc(f.poolSource, func(r rune) bool { return r <= ' ' || r == 0x7f })):
		return fmt.Errorf("--pool-source %s is not a device's path, as /dev/disk/by-id/ID", f.poolSource)
	}
	return nil
}

// hostValues is the text of the host's /etc/ws/values.yml. It holds the Mac key's fingerprint,
// which the first boot keeps root's one key by, the slot, and a cloud VM's pool device if given.
func hostValues(fingerprint string, s slot.Slot, poolSource string) string {
	pairs := []string{"WS_SECURITY_MAC_KEY_FINGERPRINT", fingerprint, "WS_SLOT", strconv.Itoa(int(s))}
	if poolSource != "" {
		pairs = append(pairs, "WS_INCUS_POOL_SOURCE", poolSource)
	}
	return values.Text(pairs...)
}

// macKey returns the SHA-256 fingerprint of the key that ssh offers the servers, as ssh-keygen -l
// prints it.
func macKey(p enginecli.Env) (string, error) {
	file := p.Getenv("HOME") + strings.TrimPrefix(seward.AuthPub, "~")
	text, err := p.Machine.ReadFile(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("%s is missing: run ws macos setup, whose seward writes it", seward.AuthPub)
	case err != nil:
		return "", err
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey(text)
	if err != nil {
		return "", fmt.Errorf("%s holds no public key, %w: run ws macos setup, whose seward writes it", seward.AuthPub, err)
	}
	return ssh.FingerprintSHA256(key), nil
}

// askPassword asks root's console password twice on stderr, and returns its hash alone.
func askPassword(c *cobra.Command, p enginecli.Env) (string, error) {
	read := func(prompt string) ([]byte, error) {
		if _, err := fmt.Fprint(c.ErrOrStderr(), prompt); err != nil {
			return nil, err
		}
		pw, err := p.Console.ReadPassword()
		_, _ = fmt.Fprintln(c.ErrOrStderr())
		return pw, err
	}
	first, err := read("root's console password on the host: ")
	if err != nil {
		return "", err
	}
	defer clear(first)
	again, err := read("again: ")
	if err != nil {
		return "", err
	}
	defer clear(again)
	switch {
	case len(first) == 0:
		return "", errors.New("root's password is empty: the console takes it")
	case string(first) != string(again):
		return "", errors.New("the two passwords differ: nothing is written")
	}
	return autoinstall.HashPassword(first)
}

// bootstrapMac runs the Mac's bootstrap, which writes ssh's config from the servers' files. why
// ends its error, the way out.
func bootstrapMac(c *cobra.Command, p enginecli.Env, why string) error {
	if err := p.Machine.Pass(c.Context(), false, "mise", "-C", "/opt/ws/macos", "bootstrap", "--yes"); err != nil {
		return fmt.Errorf("mise -C /opt/ws/macos bootstrap: %w: %s", err, why)
	}
	return nil
}
