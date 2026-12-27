package cli

import (
	"errors"
	"regexp"
	"strconv"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/macos/roles/ssh"
)

// socketName is ssh's %C, a hash in hex, which names a file.
var socketName = regexp.MustCompile(`^[0-9a-f]+$`)

// newSSHAwaitCmd returns ws macos ssh await, which /etc/ws/ssh_config runs before each session.
func newSSHAwaitCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "await SOCKET PID",
		Short: "hold the ssh PID while another one logs in to the same machine",
		Long: "ssh runs it by /etc/ws/ssh_config, before it looks for a live connection at SOCKET, its %C in ~/.ssh/ws. " +
			"It ends once one answers there, the other ssh ends, or 60 s pass. Where it cannot tell, it ends at " +
			"once and ssh logs in.",
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			if p.Euid == 0 {
				return errors.New("run it as yourself, not root")
			}
			home := p.Getenv("HOME")
			if home == "" {
				return errors.New("HOME is not set")
			}
			if !socketName.MatchString(args[0]) {
				return errors.New("SOCKET is no name of ssh's %C")
			}
			if pid, err := strconv.Atoi(args[1]); err != nil || pid < 1 {
				return errors.New("PID is no process")
			}
			ssh.Await(c.Context(), p.Machine, home, args[0], args[1])
			return nil
		},
	}
}
