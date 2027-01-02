package cli

import (
	"bufio"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/fault"
	"github.com/zadykian/ws/ubuntu/guestremoval"
	"github.com/zadykian/ws/ubuntu/roles/incus"
	"github.com/zadykian/ws/ubuntu/values"
)

// newGuestsCmd returns ws ubuntu host guests: what the maintainer does with a guest by hand, past
// what the incus role's units make from the list. forks is the host's fork service, which removes a
// guest's forks before it, and drops its listener. A guest's setup asks its socket for work.
func newGuestsCmd(p enginecli.Env, u effect.Units, forks guestremoval.Forks, socket string) *cobra.Command {
	return enginecli.Group("guests", "list, check, set up and remove the guests of WS_INCUS_GUESTS",
		guestsList(p), guestsCheck(p), guestsSetup(p, socket), guestsRemove(p, u, forks))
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
			var faults []fault.Fault
			for _, g := range v.Incus.Guests {
				faults = append(faults, incus.Inspect(c.Context(), p.Machine, held, g)...)
			}
			return report(c, p, "guests", faults, nil, fmt.Sprintf("guests: the list's %d pass each read", len(v.Incus.Guests)))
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

func guestsSetup(p enginecli.Env, socket string) *cobra.Command {
	var cutWork *bool
	c := &cobra.Command{
		Use:   "setup NAME",
		Short: "push ws and the guest's values to a guest, and run its setup",
		Long: "It pushes the host's ws and the guest's own values, then runs ws ubuntu guest setup there, " +
			"whether its plan finds a change or not. Where the host's ws names no release, the host's tree in " +
			"/opt/ws goes too, and the setup runs with --in-place. The guest must run, and where it holds another " +
			"ws, run no work.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			g, err := declared(p, args[0])
			if err != nil {
				return err
			}
			if !*cutWork {
				if err := guestBusy(c.Context(), p.Machine, socket, g.Name); err != nil {
					return err
				}
			}
			term := effect.NewTerminal(c.ErrOrStderr())
			defer term.Flush()
			out := linesOf(term, c.CommandPath())
			return settle(c.Context(), out, incus.SetUp(p.Machine, g, p.Version, true, out), false)
		},
	}
	cutWork = enginecli.CutWork(c)
	return c
}

func guestsRemove(p enginecli.Env, u effect.Units, forks guestremoval.Forks) *cobra.Command {
	return &cobra.Command{
		Use:   "remove NAME",
		Short: "delete a guest with its forks, disk, snapshots, volumes and sockets, after asking",
		Long: "Take the guest out of WS_INCUS_GUESTS first, as the next run would launch it again. Its disk, " +
			"snapshots, forks and Docker, claude and history volumes go for good, with claude's login and the " +
			"shell's history, while its values in /etc/ws/guests stay. Where a run fails or is cut off, run the " +
			"same command again, which removes the rest.",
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
			notGuest := fmt.Errorf("no guest of ws's named %s in Incus", name)
			if !incus.IsGuest(held, name) && slices.ContainsFunc(held, func(i incus.Instance) bool { return i.Name == name }) {
				return notGuest
			}
			r, err := guestremoval.Host{M: p.Machine, U: u, Forks: forks}.Read(c.Context(), held, name)
			if err != nil {
				return err
			}
			if r.None() {
				return notGuest
			}
			if data := r.Data(); len(data) > 0 {
				question, stays := "Remove what the deleted guest "+name+" left: ", "what "+name+" left stays"
				if r.Held {
					question, stays = "Delete the guest "+name+", with ", name+" stays"
				}
				if err := askYes(c, bufio.NewReader(c.InOrStdin()), question+series(data), stays); err != nil {
					return err
				}
			}
			return r.Run(c.Context(),
				func(line string) { _, _ = fmt.Fprintln(c.OutOrStdout(), line) },
				func(line string) { _, _ = fmt.Fprintln(c.ErrOrStderr(), "warning: "+line) })
		},
	}
}

// series joins names as a sentence lists them.
func series(names []string) string {
	last := len(names) - 1
	if last < 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:last], ", ") + ", and " + names[last]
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
