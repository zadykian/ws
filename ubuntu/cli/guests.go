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
	"github.com/zadykian/ws/ubuntu/roles/aptcache"
	"github.com/zadykian/ws/ubuntu/roles/gitproxy"
	"github.com/zadykian/ws/ubuntu/roles/incus"
	"github.com/zadykian/ws/ubuntu/roles/sshagent"
	"github.com/zadykian/ws/ubuntu/values"
)

// newGuestsCmd returns ws ubuntu host guests: what the maintainer does with a guest by hand, past
// what the incus role's units make from the list. forks is the host's fork service, which removes a
// guest's forks before it, and drops its listener.
func newGuestsCmd(p enginecli.Env, u effect.Units, forks guestForks) *cobra.Command {
	return enginecli.Group("guests", "list, check, set up and remove the guests of WS_INCUS_GUESTS",
		guestsList(p), guestsCheck(p), guestsSetup(p), guestsRemove(p, u, forks))
}

func guestsCheck(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "fail where a guest of the list is down or holds what is the host's",
		Long: "Each guest must run, answer incus exec and list no failed unit. It must hold none of the host's " +
			"files nor a private key, no GitHub token in gh's file, no VPN, and a miserc of the env guest alone. " +
			"It prints a line for each problem, exits 1 where any stands, and prints no line of a guest's file.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			v, err := placedHost(c.Context(), p.Machine)
			if err != nil {
				return err
			}
			held, err := incus.Instances(c.Context(), p.Machine)
			if err != nil {
				return err
			}
			var problems []string
			for _, g := range v.Incus.Guests {
				problems = append(problems, incus.Inspect(c.Context(), p.Machine, held, g)...)
			}
			return verdict(c.OutOrStdout(), problems, fmt.Sprintf("guests: the list's %d pass each read", len(v.Incus.Guests)))
		},
	}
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

func guestsList(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list each guest of the host's list, and each guest of ws's that the list lacks",
		Long: "Each line holds the guest's name, its address, and its state in Incus: Running, Stopped, or " +
			"missing where Incus holds no instance of that name. A guest of ws's that the list lacks follows, " +
			"marked as not in the list.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			v, err := placedHost(c.Context(), p.Machine)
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

func guestsSetup(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "setup NAME",
		Short: "push ws and the guest's values to a guest, and run its setup",
		Long: "It pushes the host's ws and the guest's own values, then runs ws ubuntu guest setup there, " +
			"whether its plan finds a change or not. Where the host's ws names no release, the host's tree in " +
			"/opt/ws goes too, and the setup runs with --in-place. The guest must run.",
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

func guestsRemove(p enginecli.Env, u effect.Units, forks guestForks) *cobra.Command {
	return &cobra.Command{
		Use:   "remove NAME",
		Short: "delete a guest with its disk, its Docker, claude and history volumes and its snapshots, after asking",
		Long: "Take the guest out of WS_INCUS_GUESTS first, as the next run would launch it again. The question " +
			"names its forks, and those that hold work, which go first. Its disk, snapshots and Docker, claude and " +
			"history volumes go for good, with claude's login and the shell's history, while its values in " +
			"/etc/ws/guests stay.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			name := args[0]
			// The name ends a path that root removes whole, so one as .. stops here.
			if !values.IsGuestName(name) {
				return fmt.Errorf("%q is no guest's name: one is %s", name, values.GuestNameForm)
			}
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return err
			}
			if slices.ContainsFunc(v.Incus.Guests, func(g values.Guest) bool { return g.Name == name }) {
				return fmt.Errorf("WS_INCUS_GUESTS in %s still names %s: take it out first", hostVars, name)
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
			if err := askYes(c, bufio.NewReader(c.InOrStdin()), fmt.Sprintf("Delete the guest %s, with its disk%s and its snapshots%s", name, volumeWords(), sub.question(", and its forks ")), name+" stays"); err != nil {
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
			// A fork that the guest made as its forks went would outlive it, and a guest of its name would
			// take it.
			forkErr := sub.remove(c.Context(), forks, name, say)
			if forkErr != nil {
				forkErr = fmt.Errorf("the guest %s is deleted, but some of its forks stay, which ws ubuntu host guests remove %s removes: %w", name, name, forkErr)
			}
			dropVolume := func(vol, what, until string) error {
				if err := incus.RemoveVolume(c.Context(), p.Machine, vol); err != nil {
					return fmt.Errorf("the guest %s is deleted, but not its %s: delete it with incus storage volume delete %s %s%s: %w",
						name, what, incus.PoolName, vol, until, err)
				}
				say("deleted its " + what + " " + vol)
				return nil
			}
			// A volume that stays is the last error, as the directory goes on. Forks of the guest may
			// still name its shared volumes.
			var volErrs []error
			for _, v := range incus.GuestVolumes() {
				until := ""
				if v.Shared {
					until = " once its forks are gone"
				}
				volErrs = append(volErrs, dropVolume(v.Name(name), v.Words, until))
			}
			// The agent, the git proxy and the apt cache listen in the directory, so they stop first. Its
			// key stays, as GitHub knows it.
			dirErr := sshagent.Sockets.Stop(c.Context(), u, name)
			if dirErr == nil {
				_, _ = fmt.Fprintf(c.OutOrStdout(), "stopped and disabled its agent's socket %s\n", sshagent.Sockets.Socket(name))
				dirErr = gitproxy.Sockets.Stop(c.Context(), u, name)
			}
			if dirErr == nil {
				_, _ = fmt.Fprintf(c.OutOrStdout(), "stopped and disabled its git proxy's socket %s\n", gitproxy.Sockets.Socket(name))
				dirErr = aptcache.Sockets.Stop(c.Context(), u, name)
			}
			if dirErr == nil {
				_, _ = fmt.Fprintf(c.OutOrStdout(), "stopped and disabled its apt cache's socket %s\n", aptcache.Sockets.Socket(name))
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
			return errors.Join(forkErr, dirErr, errors.Join(volErrs...))
		},
	}
}

// volumeWords names each volume of a guest in the question that remove asks, after its disk.
func volumeWords() string {
	var words strings.Builder
	for _, v := range incus.GuestVolumes() {
		words.WriteString(", its " + v.Words)
	}
	return words.String()
}

// askYes asks the question and goes on at a yes alone, so that any other answer keeps what is
// there. It reads from in, which a caller that asks again keeps, as a new reader loses what one
// buffered.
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
