package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/signal"
	"path"
	"slices"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/internal/etcws"
	"github.com/zadykian/ws/internal/sshcfg"
	"github.com/zadykian/ws/macos/roles/ikeward"
	"github.com/zadykian/ws/macos/roles/vpn"
	"github.com/zadykian/ws/macos/values"
)

func newRemoveCmd(p enginecli.Env, server *string) *cobra.Command {
	var skip bool
	c := &cobra.Command{
		Use:   "remove NAME",
		Short: "remove a server from the Mac",
		Long: "It takes NAME's key out of the secrets and gives the fleet a new key, sent to each server left, " +
			"which asks the Nano. Then it takes ikeward's profile where NAME's file names its keys, and NAME's VPN " +
			"profile where one stands, and deletes the Mac's files of NAME. The argument is the consent: it asks nothing, and refuses the Mac's last server.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			// A Ctrl-C or a SIGTERM ends the context, not ws, so that remove still removes its clone.
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			c.SetContext(ctx)
			return runRemove(c, p, *server, args[0], skip)
		},
	}
	c.Flags().BoolVar(&skip, "skip-secrets", false, "leave NAME's key in the secrets, and print it to drop by hand")
	return c
}

// runRemove drops the server called name from the Mac's files, and its key from the secrets
// where skip is false.
func runRemove(c *cobra.Command, p enginecli.Env, server, name string, skip bool) error {
	if p.Euid == 0 {
		return errors.New("run it as yourself, not root")
	}
	if server != "" {
		return errors.New("remove takes the server's name alone")
	}
	dir := values.ServersDir(p.Getenv, p.Pwd)
	if !values.IsName(name) {
		return fmt.Errorf("%s is not a server's name: %s", name, values.NameForm)
	}
	fleet := values.ReadFleet(p.Machine, dir)
	if fleet.NamesErr != nil {
		return fleet.NamesErr
	}
	names := fleet.Names()
	if !slices.Contains(names, name) {
		return fmt.Errorf("no server named %s in %s, which holds %s", name, dir, values.List(names))
	}
	// With no server left, the bootstrap would take the Mac for a stray WS_SERVERS.
	if len(names) == 1 {
		return fmt.Errorf("%s is the Mac's one server, which remove leaves", name)
	}
	// The units below skip a server whose file ws refuses, so such a file stops the removal before
	// it starts. NAME's own file is out of the count: a clash with it ends with the removal.
	stays := fleet.Without(name)
	for _, s := range stays.Servers {
		if s.Err != nil {
			return values.RefuseSibling(s.Name, s.Err)
		}
	}
	// A file that ws refuses goes all the same, as remove is the way out of it. It names no cable.
	gone, _ := fleet.Server(name)
	// Its lines that pass give ikeward's keys, and any one counts, as a refused file may hold one
	// without the rest. A refused line may have held them: then remove cannot tell.
	lines, whole := gone.Lines()
	keys := lines.IkewardDNS != "" || lines.IkewardDomains != "" || lines.IkewardFloors != ""
	var cable string
	if gone.Err == nil {
		cable = gone.Conf.CableService
	}
	// The secrets go first, as they read the host's key, then the VPN's profiles, then the host. A
	// failure of any leaves the server whole, and remove runs again.
	byHand, err := dropSecrets(c, p, name, skip, stays)
	if err != nil {
		return fmt.Errorf("%w: %s stays on the Mac: run remove again", err, name)
	}
	unsure := false
	if keys {
		sw := ikeward.Switch{M: p.Machine, Out: c.OutOrStdout()}
		// A Ctrl-C would kill sudo mid-step and leave ikeward running, as for on: ikeward gets it
		// from the terminal and ends by itself.
		if err := sw.Uninstall(context.WithoutCancel(c.Context()), "ws macos servers remove "+name); err != nil {
			return fmt.Errorf("%s stays on the Mac: %w", name, err)
		}
	} else if !whole {
		if unsure, err = ikeward.Installed(p.Machine); err != nil {
			return fmt.Errorf("%s stays on the Mac: %w", name, err)
		}
	}
	// The profile's name is the server's, whatever its file holds now.
	if _, err := vpn.Uninstall(c.Context(), p.Machine, name, "ws macos servers remove "+name); err != nil {
		return fmt.Errorf("%s stays on the Mac: %w", name, err)
	}
	if err := forgetHost(c, p, name); err != nil {
		return err
	}
	files := path.Dir(values.ServerPath(dir, name))
	rm := p.Machine.Run
	if etcws.Holds(files) {
		rm = p.Machine.RunRoot
	}
	if _, err := rm(c.Context(), "rm", "-rf", files); err != nil {
		return fmt.Errorf("cannot remove the files of %s: %w", name, err)
	}
	if _, err := fmt.Fprintf(c.OutOrStdout(), "removed %s\n", name); err != nil {
		return err
	}
	// The bootstrap takes the rest off: ssh's unit takes the host.
	err = bootstrapMac(c, p, "run it again to take "+name+"'s host off")
	for _, line := range byHand {
		_, _ = fmt.Fprintln(c.OutOrStdout(), line)
	}
	if unsure {
		_, _ = fmt.Fprintf(c.OutOrStdout(), "By hand: remove could not read whether %s's file held ikeward's keys: where "+
			"ikeward's profile is %s's, run ws macos ikeward uninstall\n", name, name)
	}
	if cable != "" {
		_, _ = fmt.Fprintln(c.OutOrStdout(), cableByHand(cable))
	}
	return err
}

// cableByHand is the line by hand for a cable's service that a server's file drops: the service
// keeps the settings that the cable's command gave it.
func cableByHand(service string) string {
	return fmt.Sprintf("By hand: the cable's service %s keeps 10.77.0.2: name it in another server's "+
		"WS_CABLE_SERVICE, or delete it in System Settings", service)
}

// forgetHost drops the lines of name's host, host.NAME, and of its guests, GUEST.NAME, from
// known_hosts, as a new machine under the name offers other keys. A missing file has none. A link
// is left to the maintainer, who chose where it points.
func forgetHost(c *cobra.Command, p enginecli.Env, name string) error {
	file := p.Getenv("HOME") + "/.ssh/known_hosts"
	host := sshcfg.HostOf(name)
	info, err := p.Machine.Stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Link != "" {
		_, err = fmt.Fprintf(c.OutOrStdout(), "By hand: %s is a link to %s: delete the lines of %s and of its guests, "+
			"GUEST.%s, there\n", file, info.Link, host, name)
		return err
	}
	text, err := p.Machine.ReadFile(file)
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", file, err)
	}
	for _, known := range knownNames(text, name) {
		if _, err := p.Machine.Run(c.Context(), "ssh-keygen", "-R", known); err != nil {
			return fmt.Errorf("cannot drop %s from %s: %w", known, file, err)
		}
	}
	return nil
}

// knownNames lists the names of known_hosts that the server name leaves. They are its host's and
// its default guests', which ssh-keygen finds hashed too, then each other plain name under .NAME.
// A pattern and a marked line, as @cert-authority, are the maintainer's own.
func knownNames(text []byte, name string) []string {
	names := []string{sshcfg.HostOf(name), sshcfg.MainGuest + "." + name, sshcfg.ReviewGuest + "." + name}
	for line := range strings.Lines(string(text)) {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") || strings.HasPrefix(fields[0], "@") {
			continue
		}
		for _, known := range strings.Split(fields[0], ",") {
			bare := known
			if rest, ok := strings.CutPrefix(bare, "["); ok {
				bare, _, _ = strings.Cut(rest, "]")
			}
			if strings.HasSuffix(bare, "."+name) && !strings.ContainsAny(bare, "*?!") && !slices.Contains(names, known) {
				names = append(names, known)
			}
		}
	}
	return names
}
