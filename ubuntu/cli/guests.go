package cli

import (
	"bufio"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/aptcache"
	"github.com/zadykian/ws/ubuntu/roles/gitproxy"
	"github.com/zadykian/ws/ubuntu/roles/incus"
	"github.com/zadykian/ws/ubuntu/roles/sshagent"
	"github.com/zadykian/ws/ubuntu/values"
)

// newGuestsCmd returns ws ubuntu host guests: what the maintainer does with a guest by hand, past
// what the incus role's units make from the list.
// forks is the host's fork service, which removes a guest's forks before it, and drops its listener.
func newGuestsCmd(p enginecli.Env, u effect.Units, forks guestForks) *cobra.Command {
	return enginecli.Group("guests", "list, set up and remove the guests of WS_INCUS_GUESTS",
		guestsList(p), guestsSetup(p), guestsRemove(p, u, forks))
}

// declared returns the guest of the host's list called name.
func declared(p enginecli.Env, name string) (values.Guest, error) {
	v, err := values.LoadHost(p.Machine, hostVars)
	if err != nil {
		return values.Guest{}, err
	}
	for _, g := range v.Incus.Guests {
		if g.Name == name {
			return g, nil
		}
	}
	return values.Guest{}, fmt.Errorf("WS_INCUS_GUESTS in %s names no guest %s", hostVars, name)
}

// guestsList returns ws ubuntu host guests list.
func guestsList(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list each guest of the host's list, and each guest of ws's that the list lacks",
		Long: "Each line holds the guest's name, its address, and its state in Incus: Running, Stopped, or " +
			"missing where Incus holds no instance of that name. A guest of ws's that the list lacks follows, " +
			"marked as not in the list.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return err
			}
			held, err := incus.Instances(c.Context(), p.Machine)
			if err != nil {
				return err
			}
			state := func(name string) string {
				if i := slices.IndexFunc(held, func(i incus.Instance) bool { return i.Name == name }); i >= 0 {
					return held[i].Status
				}
				return "missing"
			}
			for _, g := range v.Incus.Guests {
				_, _ = fmt.Fprintf(c.OutOrStdout(), "%s\t%s\t%s\n", g.Name, g.Address, state(g.Name))
			}
			for _, name := range incus.Strays(held, v.Incus.Guests) {
				_, _ = fmt.Fprintf(c.OutOrStdout(), "%s\t-\t%s\tnot in WS_INCUS_GUESTS\n", name, state(name))
			}
			return nil
		},
	}
}

// guestsSetup returns ws ubuntu host guests setup.
func guestsSetup(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "setup NAME",
		Short: "push ws and the guest's values to a guest, and run its setup",
		Long: "It pushes the host's ws and the guest's own values, /etc/ws/guests/NAME/values.yml where it exists, " +
			"then runs ws ubuntu guest setup in the guest, whether its own plan finds a change or not. " +
			"Where the host's ws names no release, it pushes the host's tree in /opt/ws too, where the guest's " +
			"differs, and the setup runs it with --in-place. The guest must run.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			g, err := declared(p, args[0])
			if err != nil {
				return err
			}
			term := effect.NewTerminal(c.ErrOrStderr())
			defer term.Flush()
			out := linesOf(term, c.CommandPath())
			return settle(c.Context(), out, incus.SetUp(p.Machine, g, p.Version, true, out), false)
		},
	}
}

// guestsRemove returns ws ubuntu host guests remove.
func guestsRemove(p enginecli.Env, u effect.Units, forks guestForks) *cobra.Command {
	return &cobra.Command{
		Use:   "remove NAME",
		Short: "delete a guest with its disk, its Docker and claude volumes and its snapshots, after asking",
		Long: "It deletes the instance of a guest of ws's, which takes the profile ws, after it asks. The disk, " +
			"its Docker volume, its claude volume, with claude's transcripts, memory and login, and the snapshots go with it. So do its agent's, its git proxy's and its apt cache's sockets, stopped and disabled, and the guest's directory of " +
			"sockets on the host, with its line of " +
			"tmpfiles's config. It refuses a guest that WS_INCUS_GUESTS still names, as the next " +
			"run of the guests unit would launch it again, so take it out of the list first. The guest's forks go " +
			"first, by the fork service, and the question names them and those that hold work. A fork that the guest makes " +
			"after the question goes too, after the guest where it came as its forks went. Once the guest is gone, a " +
			"rerun removes the forks it left, then its claude volume. It leaves the guest's " +
			"values in /etc/ws/guests.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			name := args[0]
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return err
			}
			if slices.ContainsFunc(v.Incus.Guests, func(g values.Guest) bool { return g.Name == name }) {
				return fmt.Errorf("WS_INCUS_GUESTS in %s still names %s: take it out first, or the guests unit launches it again", hostVars, name)
			}
			held, err := incus.Instances(c.Context(), p.Machine)
			if err != nil {
				return err
			}
			if !incus.IsGuest(held, name) {
				return removeLeft(c, p.Machine, forks, held, name)
			}
			sub, err := subtreeOf(c.Context(), forks, held, name)
			if err != nil {
				return err
			}
			if err := askYes(c, bufio.NewReader(c.InOrStdin()), fmt.Sprintf("Delete the guest %s, with its disk, its Docker volume, its claude volume and its snapshots%s", name, sub.question(", and its forks ")), name+" stays"); err != nil {
				return err
			}
			say := func(line string) { _, _ = fmt.Fprintln(c.OutOrStdout(), line) }
			if err := sub.remove(c.Context(), forks, name, say); err != nil {
				return fmt.Errorf("%w, so the guest stays", err)
			}
			if err := incus.Remove(c.Context(), p.Machine, name); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(c.OutOrStdout(), "deleted the guest %s\n", name)
			// A fork that the guest made as its forks went would outlive it, and a guest of its name would take it.
			forkErr := sub.remove(c.Context(), forks, name, say)
			if forkErr != nil {
				forkErr = fmt.Errorf("the guest %s is deleted, but not each fork it made as its forks went, which ws ubuntu host guests remove %s removes: %w", name, name, forkErr)
			}
			// A volume that stays is the last error, as the directory goes on.
			volErr := incus.RemoveVolume(c.Context(), p.Machine, handles.DockerVolume(name))
			if volErr == nil {
				_, _ = fmt.Fprintf(c.OutOrStdout(), "deleted its Docker volume %s\n", handles.DockerVolume(name))
			}
			claudeErr := incus.RemoveVolume(c.Context(), p.Machine, handles.ClaudeVolume(name))
			if claudeErr == nil {
				_, _ = fmt.Fprintf(c.OutOrStdout(), "deleted its claude volume %s\n", handles.ClaudeVolume(name))
			}
			// The agent, the git proxy and the apt cache listen in the directory, so they stop first. Its key stays, as GitHub knows it.
			dirErr := sshagent.StopGuest(c.Context(), u, name)
			if dirErr == nil {
				_, _ = fmt.Fprintf(c.OutOrStdout(), "stopped and disabled its agent's socket ws-ssh-agent@%s.socket\n", name)
				dirErr = gitproxy.StopGuest(c.Context(), u, name)
			}
			if dirErr == nil {
				_, _ = fmt.Fprintf(c.OutOrStdout(), "stopped and disabled its git proxy's socket %s\n", gitproxy.Socket(name))
				dirErr = aptcache.StopGuest(c.Context(), u, name)
			}
			if dirErr == nil {
				_, _ = fmt.Fprintf(c.OutOrStdout(), "stopped and disabled its apt cache's socket %s\n", aptcache.GuestSocket(name))
				dirErr = incus.RemoveDir(c.Context(), p.Machine, name)
			}
			if dirErr == nil {
				_, _ = fmt.Fprintf(c.OutOrStdout(), "deleted its directory %s and its line of %s\n", incus.GuestDir{Name: name}.Path(), incus.DirsConf)
				// A service that is down holds no listener of the guest, so its refusal is a warning.
				if err := forks.Reload(c.Context()); err != nil {
					_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: the fork service did not drop the guest's listener: %v\n", err)
				}
			}
			if dirErr != nil {
				dirErr = fmt.Errorf("the guest %s is deleted, but not its directory %s: %w", name, incus.GuestDir{Name: name}.Path(), dirErr)
			}
			if volErr != nil {
				volErr = fmt.Errorf("the guest %s is deleted, but not its Docker volume: delete it with incus storage volume delete %s %s: %w",
					name, incus.PoolName, handles.DockerVolume(name), volErr)
			}
			if claudeErr != nil {
				claudeErr = fmt.Errorf("the guest %s is deleted, but not its claude volume, which forks of it may still name: "+
					"delete it with incus storage volume delete %s %s once they are gone: %w",
					name, incus.PoolName, handles.ClaudeVolume(name), claudeErr)
			}
			if err := errors.Join(forkErr, dirErr, volErr, claudeErr); err != nil {
				return err
			}
			return nil
		},
	}
}

// askYes asks the question and goes on at a yes alone, so that any other answer keeps what is there.
// It reads from in, which a caller that asks again keeps, as a new reader loses what one buffered.
func askYes(c *cobra.Command, in *bufio.Reader, question, stays string) error {
	_, _ = fmt.Fprintf(c.ErrOrStderr(), "%s? (yes/no) [no]: ", question)
	answer, err := in.ReadString('\n')
	if err != nil && answer == "" {
		return fmt.Errorf("no answer, so %s", stays)
	}
	if strings.TrimSpace(answer) != "yes" {
		return fmt.Errorf("not confirmed, so %s", stays)
	}
	return nil
}
