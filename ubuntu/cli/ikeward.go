package cli

import (
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/ubuntu/roles/ikeward"
	"github.com/zadykian/ws/ubuntu/values"
)

// newIkewardCmd returns ws ubuntu host ikeward: the commands that the ikeward role's units run.
// The wait is tries tries, pause apart.
func newIkewardCmd(p enginecli.Env, tries int, pause time.Duration) *cobra.Command {
	return enginecli.Group("ikeward", "the ikeward role's check, install and wait, which its units run, the doctor's status, "+
		"and the VPN's values, which the secrets task writes",
		newIkewardCheckCmd(p), newIkewardInstallCmd(p), newIkewardStatusCmd(p), newIkewardValuesCmd(p),
		newIkewardWaitCmd(p, tries, pause))
}

func newIkewardValuesCmd(p enginecli.Env) *cobra.Command {
	c := &cobra.Command{
		Use:   "values",
		Short: "write the VPN's resolver, domains and floors from the run's secrets, before the bootstrap",
		Long: "The host's secrets task runs it before the bootstrap, whose templates read " + values.VPNFile +
			", the VPN's switch. It writes the file, root's alone, from " + ikewardinstall.DNSVar + ", " +
			ikewardinstall.DomainsVar + " and " + ikewardinstall.FloorsVar + " where WS_VPN is true and " +
			ikewardinstall.P12Var + " is set, removes it otherwise, and keeps it outside that run. It refuses " +
			"a missing value, a resolver outside the floors, a floor over the host's networks or a value of " +
			"the wrong form, and quotes none.",
		Args: cobra.NoArgs,
	}
	plan := c.Flags().Bool("plan", false, "change nothing, and exit 2 where a change is due")
	c.RunE = func(c *cobra.Command, _ []string) error {
		term := effect.NewTerminal(c.ErrOrStderr())
		defer term.Flush()
		lines := linesOf(term, c.CommandPath())
		h, err := values.ReadHost(p.Machine, hostVars)
		if err != nil {
			return err
		}
		rs, err := ikeward.Values(p.Machine, h, p.TaskEnv(secretsTask))
		if err != nil {
			return err
		}
		err = settle(c.Context(), lines, rs, *plan)
		if errors.Is(err, enginecli.ErrDue) {
			return engine.ExitStatus{Code: 2, Err: err}
		}
		return err
	}
	return c
}

func newIkewardStatusCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "fail where the host's VPN is down, as one ikeward status says",
		Long: "A host whose VPN is off runs none, and passes with a note. It runs ikeward " +
			"status once and prints none of its standard output. Where it fails, it prints the failure with " +
			"ikeward's error output, and exits 1.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return err
			}
			if !v.Ikeward.On() {
				_, err := fmt.Fprintln(c.OutOrStdout(), "ikeward: the VPN is off, so the host runs none")
				return err
			}
			var problems []string
			if _, err := p.Machine.Run(c.Context(), ikewardinstall.Binary, "status"); err != nil {
				problems = append(problems, fmt.Sprintf("ikeward status failed: %v", err))
			}
			return verdict(c.OutOrStdout(), problems, "ikeward: the VPN is up")
		},
	}
}

func newIkewardCheckCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "fail where the host's VPN is off, or the run's secrets hold no profile for it",
		Long: "It fails where the VPN is off: WS_VPN is false, or the secrets task wrote no " + values.VPNFile +
			", as their WS_VPN_P12 is empty. In the run of that task, it fails where a file of the profile is " +
			"empty, as install would.",
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			_, err := ikewardReady(p, nil)
			return err
		},
	}
}

// ikewardReady returns the install of the profile from the secrets task's env, which says on out.
// It fails where the VPN is off, or the run's secrets hold no profile for it. A check, which applies
// nothing, passes no out.
func ikewardReady(p enginecli.Env, out effect.Out) (ikeward.Install, error) {
	v, err := values.LoadHost(p.Machine, hostVars)
	if err != nil {
		return ikeward.Install{}, err
	}
	if !v.Ikeward.On() {
		return ikeward.Install{}, errors.New("the VPN is off: WS_VPN is false, or the secrets hold no WS_VPN_P12")
	}
	profile, inRun, err := ikeward.ProfileFrom(p.TaskEnv(secretsTask))
	if err != nil {
		return ikeward.Install{}, err
	}
	i := ikeward.Install{M: p.Machine, Out: out, Values: v.Ikeward, Profile: profile, InRun: inRun}
	return i, i.Ready()
}

func newIkewardInstallCmd(p enginecli.Env) *cobra.Command {
	c := &cobra.Command{
		Use:   "install",
		Short: "run ikeward install from the profile of the run's secrets, where its dry run says it would change anything",
		Long: "In the run of the host's secrets task, it runs ikeward install where its dry run says it would " +
			"change something. It fails where check would, and outside that run nothing is due.",
		Args: cobra.NoArgs,
	}
	check := c.Flags().Bool("check", false, "fail where install would change anything, and change nothing")
	c.RunE = func(c *cobra.Command, _ []string) error {
		term := effect.NewTerminal(c.ErrOrStderr())
		defer term.Flush()
		lines := linesOf(term, c.CommandPath())
		i, err := ikewardReady(p, lines)
		if err != nil {
			return err
		}
		return settle(c.Context(), lines, []resource.Resource{i}, *check)
	}
	return c
}

func newIkewardWaitCmd(p enginecli.Env, tries int, pause time.Duration) *cobra.Command {
	c := &cobra.Command{
		Use:   "wait",
		Short: "wait for ikeward status to pass, as the VPN comes up",
		Long: "It runs ikeward status until it passes, up to 12 times, 10 s apart, as a later unit may need the " +
			"VPN. Outside the secrets task's run, or without the profile's variables, nothing is due.",
		Args: cobra.NoArgs,
	}
	check := c.Flags().Bool("check", false, "fail where the VPN is down and the run would wait, and change nothing")
	c.RunE = func(c *cobra.Command, _ []string) error {
		term := effect.NewTerminal(c.ErrOrStderr())
		defer term.Flush()
		lines := linesOf(term, c.CommandPath())
		w := ikeward.Status{M: p.Machine, Out: lines, Tries: tries, Wait: pause, InRun: ikeward.InRun(p.TaskEnv(secretsTask))}
		return settle(c.Context(), lines, []resource.Resource{w}, *check)
	}
	return c
}
