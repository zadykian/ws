package ikeward

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/ubuntu/values"
)

const binary = ikewardinstall.Binary

// exitChanged is ikeward install --exit-code's exit where install would change anything.
const exitChanged = 4

// Install runs ikeward install from the profile of the run's env, where its dry run finds a change.
// In a run without the secrets, it says so and plans nothing. InRun is ProfileFrom's set.
type Install struct {
	M       effect.Machine
	Out     effect.Out
	Values  values.Ikeward
	Profile Profile
	InRun   bool
}

// Ready fails where the run gives the secrets but not both of the profile's files. A run without
// the secrets passes. The error names the profile and the variables, and holds no value.
func (i Install) Ready() error {
	if i.Values.Profile == "" || !i.InRun || i.profile().present() {
		return nil
	}
	return fmt.Errorf("WS_IKEWARD_PROFILE is %s, and %s or %s is empty", i.Values.Profile, ikewardinstall.P12Var,
		ikewardinstall.SswanVar)
}

func (i Install) profile() profile {
	return profile{m: i.M, name: i.Values.Profile, files: i.Profile}
}

func (i Install) args(p profile) []string {
	return ikewardinstall.Args(p.base(), i.Values.DNS, i.Values.Domains, i.Values.Floors)
}

// run runs install with the flags, the password on its input. It returns 0 or exitChanged with
// install's output, and an error for any other exit. ikeward's error holds no key and no password.
func (i Install) run(ctx context.Context, p profile, flags ...string) (int, string, error) {
	out, err := i.M.RunInput(ctx, []byte(i.Profile.Password), binary,
		append(i.args(p), append(flags, "--exit-code")...)...)
	var ee *exec.ExitError
	switch {
	case err == nil:
		return 0, string(out), nil
	case errors.As(err, &ee) && ee.ExitCode() == exitChanged:
		return exitChanged, string(out), nil
	}
	return 0, "", fmt.Errorf("ikeward install: %w", err)
}

type installNow struct {
	i      Install
	dryRun string
}

func (c installNow) String() string {
	return "run ikeward install, which would change:\n" + strings.TrimRight(c.dryRun, "\n")
}

func (c installNow) Apply(ctx context.Context) error {
	p := c.i.profile()
	return p.with(ctx, func() error {
		_, _, err := c.i.run(ctx, p)
		return err
	})
}

// Plan plans install where its dry run finds a change.
func (i Install) Plan(ctx context.Context) ([]resource.Change, error) {
	if !i.InRun {
		i.Out.Say("ikeward install: the run holds no secrets, so the VPN stays unchanged")
		return nil, nil
	}
	if err := i.Ready(); err != nil {
		return nil, err
	}
	p := i.profile()
	var changes []resource.Change
	err := p.with(ctx, func() error {
		code, dry, err := i.run(ctx, p, "--dry-run")
		if code == exitChanged {
			changes = []resource.Change{installNow{i, dry}}
		}
		return err
	})
	return changes, err
}
