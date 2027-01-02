package cli

import (
	"fmt"
	"path"
	"strconv"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/etcws"
	"github.com/zadykian/ws/internal/slot"
	"github.com/zadykian/ws/macos/values"
)

// addSlot returns the slot of the server called name: its own with --rewrite, else the smallest
// free. The host was set up by its own, so a file that does not read, or whose WS_SLOT is bad or set
// twice, takes no other in its place.
func addSlot(fleet values.Fleet, name string, f serverFlags, dir string) (slot.Slot, error) {
	if fleet.NamesErr != nil {
		return 0, fleet.NamesErr
	}
	own, held := fleet.Server(name)
	switch {
	case held && !f.rewrite:
		return 0, fmt.Errorf("server %s is the Mac's already: pass --rewrite to write its answers again", name)
	case !held && f.rewrite:
		return 0, fmt.Errorf("no server named %s in %s to write again: drop --rewrite", name, dir)
	}
	// A refused file stops the bootstrap at its end, so the add would leave ssh without the server.
	if err := fleet.Without(name).Refused(); err != nil {
		return 0, err
	}
	if held {
		s, err := own.Slot()
		if err != nil {
			return 0, fmt.Errorf("server %s: %w: fix the file by hand, and set WS_SLOT there to the slot of "+
				"the host's /etc/ws/values.yml", name, err)
		}
		return s, nil
	}
	s, ok := fleet.FreeSlot()
	if !ok {
		return 0, fmt.Errorf("every slot, 0 to %d, is a server's: remove one by ws macos servers remove NAME",
			slot.Last)
	}
	return s, nil
}

// serverValues is the Mac's file of the server: its slot, as FreeSlot reads each server's, and the
// public address and port.
func serverValues(s slot.Slot, f serverFlags) string {
	return values.Text("WS_SLOT", strconv.Itoa(int(s)), "WS_PUBLIC_ADDRESS", f.address, "WS_PUBLIC_SSH_PORT", f.port)
}

// writeServer replaces the Mac's file of the server whole, so a failed write keeps the slot in the
// old one. It writes through sudo where /etc/ws holds the file, as remove takes it.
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
	if err := p.Machine.WriteAtomic(file, []byte(text), effect.Attrs{UID: -1, GID: -1, Mode: etcws.FileMode}); err != nil {
		return fmt.Errorf("cannot write %s: %w", file, err)
	}
	return nil
}
