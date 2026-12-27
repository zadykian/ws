package cli

import (
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/check"
	"github.com/zadykian/ws/internal/autoinstall"
	"github.com/zadykian/ws/internal/loginkeys"
	"github.com/zadykian/ws/internal/slot"
	"github.com/zadykian/ws/macos/values"
)

// serverFlags are servers add's flags: the installer's volume or a cloud VM's pool, and the public
// address and port that reach the host.
type serverFlags struct {
	volume, target, address, port, poolSource string
	rewrite                                   bool
}

func newAddCmd(p enginecli.Env, server *string) *cobra.Command {
	var f serverFlags
	c := &cobra.Command{
		Use:   "add NAME",
		Short: "add a server to the Mac, with the answers that set up its host at the first boot",
		Long: "It writes NAME's file at the smallest free slot, then the answers: user-data on --volume for " +
			"--target metal, or a cloud-config on stdout for cloud. They hold ws's own login keys, root's " +
			"console password hash and no secret. Then it runs the Mac's bootstrap, so that ssh reaches the host as host.NAME, and " +
			"ws macos servers enroll gives the host its secrets once it has booted.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return runAdd(c, p, *server, args[0], f)
		},
	}
	c.Flags().StringVar(&f.volume, "volume", "", "the mounted volume, FAT and labelled CIDATA, that the installer reads")
	c.Flags().StringVar(&f.target, "target", "", "required, the server's kind: metal, a machine that the "+
		"installer sets up, or cloud, a VM")
	c.Flags().StringVar(&f.address, "address", "", "required, the public name or address that reaches the host: "+
		"a home router's, or a cloud VM's")
	c.Flags().StringVar(&f.port, "port", "", "required, the public TCP port at --address that reaches the host's SSH")
	c.Flags().StringVar(&f.poolSource, "pool-source", "", "a cloud VM's device that its pool takes whole")
	c.Flags().BoolVar(&f.rewrite, "rewrite", false, "write the answers again for a server of the Mac's, at its slot")
	return c
}

// runAdd writes the server called name's answers and its file on the Mac, once every refusal has
// passed, and then runs the Mac's bootstrap.
func runAdd(c *cobra.Command, p enginecli.Env, server, name string, f serverFlags) error {
	if err := addRefusal(p, server, name, f); err != nil {
		return err
	}
	if !f.cloud() {
		if _, err := cidata(c.Context(), p.Machine, f.volume); err != nil {
			return err
		}
	}
	release, err := autoinstall.ReleaseOf(p.Version, p.InstallSum, p.Releases)
	if err != nil {
		return err
	}
	dir := values.ServersDir(p.Getenv, p.Pwd)
	fleet := values.ReadFleet(p.Machine, dir)
	s, err := addSlot(fleet, name, f, dir)
	if err != nil {
		return err
	}
	mac := serverValues(s, f)
	if err := fleet.Admits(dir, name, mac); err != nil {
		return err
	}
	hash, err := askPassword(c, p)
	if err != nil {
		return err
	}
	// ws's own keys, not the Mac's WS_KEYS: a new host follows the releases, as hostValues names none.
	a := autoinstall.Answers{Hostname: name, PasswordHash: hash, Keys: loginkeys.Default(), Values: hostValues(s, f.poolSource)}
	if f.cloud() {
		return addCloud(c, p, dir, name, mac, release, a)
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
		"them, forward the router's TCP port %s to the host's 22, then run ws macos servers enroll --server %s\n",
		name, f.volume, s, f.port, name); err != nil {
		return err
	}
	if err := noteReleases(c, release); err != nil {
		return err
	}
	return bootstrapMac(c, p, "run it again to write ssh's config for "+name)
}

// noteReleases names an address that is not GitHub's on stderr, once the answers stand, so that a
// WS_RELEASES_URL set by mistake shows. The answers pin install.sh alone: ws and its sum come from
// the one address, so over plain HTTP nothing vouches for them.
func noteReleases(c *cobra.Command, r autoinstall.Release) error {
	if r.Releases == "" {
		return nil
	}
	note := "the new host installs install.sh and ws from %s, as WS_RELEASES_URL is set\n"
	if r.PlainHTTP() {
		note = "the new host installs install.sh and ws from %s, as WS_RELEASES_URL is set, and over http:// " +
			"nothing checks that ws: boot the host on a network that you trust alone\n"
	}
	_, err := fmt.Fprintf(c.ErrOrStderr(), note, r.Releases)
	return err
}

// addCloud writes the Mac's file of a cloud VM, and its cloud-config on stdout alone. The
// bootstrap's output goes to stderr, so that the person may pipe the config.
func addCloud(c *cobra.Command, p enginecli.Env, dir, name, mac string, r autoinstall.Release,
	a autoinstall.Answers) error {
	data, err := autoinstall.CloudConfig(r, a)
	if err != nil {
		return err
	}
	if err := writeServer(c, p, dir, name, mac); err != nil {
		return err
	}
	if _, err := c.OutOrStdout().Write(data); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(c.ErrOrStderr(), "wrote %s's cloud-config to stdout: paste it into the provider's "+
		"form, then run ws macos servers enroll --server %s once the VM has booted\n", name, name); err != nil {
		return err
	}
	if err := noteReleases(c, r); err != nil {
		return err
	}
	return bootstrapMac(c, p, "run it again to write ssh's config for "+name)
}

func (f serverFlags) cloud() bool { return f.target == "cloud" }

// addRefusal refuses the user, the name and the flags, before ws reads anything.
func addRefusal(p enginecli.Env, server, name string, f serverFlags) error {
	switch {
	case p.Euid == 0:
		return errors.New("run it as yourself, not root")
	case server != "":
		return errors.New("servers add takes the server's name alone, not --server")
	case !values.IsName(name):
		return fmt.Errorf("%s is not a server's name: %s", name, values.NameForm)
	case f.target == "":
		return errors.New("servers add needs --target, the server's kind: metal or cloud")
	case f.target != "metal" && f.target != "cloud":
		return fmt.Errorf("--target %s is not metal or cloud", f.target)
	case f.address == "" || f.port == "":
		return errors.New("servers add needs --address and --port, the public address and port that reach " +
			"the host's SSH")
	case f.cloud() && f.volume != "":
		return errors.New("--volume is the installer's, and a cloud VM takes the cloud-config on stdout: drop it")
	case !f.cloud() && f.poolSource != "":
		return errors.New("--pool-source is a cloud VM's: pass --target cloud")
	case !f.cloud() && f.volume == "":
		return errors.New("--target metal needs --volume, the installer's volume")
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

// hostValues is the text of the host's /etc/ws/values.yml: the slot, and a cloud VM's pool device
// if given. It names no WS_KEYS, which would hold back each release's change of ws's own list.
func hostValues(s slot.Slot, poolSource string) string {
	pairs := []string{"WS_SLOT", strconv.Itoa(int(s))}
	if poolSource != "" {
		pairs = append(pairs, "WS_INCUS_POOL_SOURCE", poolSource)
	}
	return values.Text(pairs...)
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
