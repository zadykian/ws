package cli

import (
	"fmt"
	"path"
	"strconv"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/internal/etcws"
	"github.com/zadykian/ws/internal/slot"
	"github.com/zadykian/ws/macos/values"
)

// addSlot returns the slot of the server called name: its own with --rewrite, else the smallest
// free. With --rewrite it returns the lines of the server's file that the flags do not set too.
func addSlot(fleet values.Fleet, name string, f serverFlags, dir string) (slot.Slot, string, error) {
	if fleet.NamesErr != nil {
		return 0, "", fleet.NamesErr
	}
	own, held := fleet.Server(name)
	switch {
	case held && !f.rewrite:
		return 0, "", fmt.Errorf("server %s is the Mac's already: pass --rewrite to write its answers again", name)
	case !held && f.rewrite:
		return 0, "", fmt.Errorf("no server named %s in %s to write again: drop --rewrite", name, dir)
	}
	// A refused file stops the bootstrap at its end, so the add would leave ssh without the server.
	for _, s := range fleet.Without(name).Servers {
		if s.Err != nil {
			return 0, "", values.RefuseSibling(s.Name, s.Err)
		}
	}
	if held {
		lines, _ := own.Lines()
		return lines.HostSlot(), keptValues(lines, !f.cloud()), nil
	}
	s, ok := fleet.FreeSlot()
	if !ok {
		return 0, "", fmt.Errorf("every slot, 0 to %d, is a server's: remove one by ws macos servers remove NAME",
			slot.Last)
	}
	return s, "", nil
}

// keptValues returns the lines of the keys that a rewrite keeps from c, which no flag sets. They
// are the VPN's, and the cable's where lan says the new target is the LAN: a cloud VM takes none.
func keptValues(c values.Conf, lan bool) string {
	keys := []string{"WS_IKEWARD_DNS", "WS_IKEWARD_DOMAINS", "WS_IKEWARD_FLOORS"}
	if lan {
		keys = append([]string{"WS_CABLE_SERVICE", "WS_CABLE_INTERFACE"}, keys...)
	}
	var pairs []string
	for _, k := range keys {
		if v := c.Value(k); v != "" {
			pairs = append(pairs, k, v)
		}
	}
	return values.Text(pairs...)
}

// droppedCable returns the cable's service of name's file where a rewrite to a cloud VM drops it.
func droppedCable(fleet values.Fleet, name string, f serverFlags) string {
	own, held := fleet.Server(name)
	if !held || !f.rewrite || !f.cloud() {
		return ""
	}
	lines, _ := own.Lines()
	return lines.CableService
}

// serverValues is the Mac's file of the server: its slot always, as FreeSlot reads each server's,
// and a cloud VM's way.
func serverValues(s slot.Slot, f serverFlags) string {
	pairs := []string{"WS_SLOT", strconv.Itoa(int(s))}
	if f.cloud() {
		pairs = append(pairs, "WS_TARGET", "cloud", "WS_REMOTE", f.address, "WS_REMOTE_SSH_PORT", f.port)
	}
	return values.Text(pairs...)
}

// writeServer writes the Mac's file of the server, through sudo where /etc/ws holds it, as remove
// takes it.
func writeServer(c *cobra.Command, p enginecli.Env, dir, name, text string) error {
	file := values.ServerPath(dir, name)
	if etcws.Holds(file) {
		if _, err := p.Machine.RunRoot(c.Context(), "mkdir", "-p", "-m", "0755", path.Dir(file)); err != nil {
			return fmt.Errorf("cannot make %s: %w", path.Dir(file), err)
		}
		return p.Machine.WriteRootFile(file, []byte(text), etcws.FileMode)
	}
	if _, err := p.Machine.Run(c.Context(), "mkdir", "-p", path.Dir(file)); err != nil {
		return fmt.Errorf("cannot make %s: %w", path.Dir(file), err)
	}
	return p.Machine.WriteFile(file, []byte(text), etcws.FileMode)
}
