// Package ikeward installs ikeward's VPN profile on the Mac, from a server's secrets, by ikeward's
// own install, and switches the VPN beside the tunnel daemons. The role's units install the tools
// alone.
package ikeward

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/macos/values"
)

// RunDir holds the profile's files while install runs, root's and 0700. /var/run is on disk on
// macOS, so a crash leaves them, root's and 0600, until the next install removes them.
const RunDir = "/var/run/ws-ikeward"

// Profile is the VPN's client profile, as a server's secrets hold it: the two files ikeward reads,
// the .p12 decoded, and the .p12's password.
type Profile struct {
	P12, Sswan, Password []byte
}

// Install runs ikeward's install for the server that the Mac calls Name, whose values hold DNS,
// Domains and Floors. ikeward names its files by Name, never by a value of the secrets. DryRun
// passes --dry-run to ikeward alone: the files are written all the same.
type Install struct {
	M effect.Machine
	// Out takes ikeward's output.
	Out             io.Writer
	Name, DNS       string
	Domains, Floors []string
	DryRun          bool
}

// Run writes the profile's files in RunDir, made anew, and runs install with the password on its
// standard input alone. RunDir goes whatever install returns, on a context that no Ctrl-C ends.
func (i Install) Run(ctx context.Context, p Profile) (err error) {
	if !values.IsName(i.Name) {
		return fmt.Errorf("%q is no server's name: %s", i.Name, values.NameForm)
	}
	for _, in := range []struct {
		name  string
		value []byte
	}{{ikewardinstall.P12Var, p.P12}, {ikewardinstall.SswanVar, p.Sswan}, {ikewardinstall.PasswordVar, p.Password}} {
		if len(in.value) == 0 {
			return fmt.Errorf("%s of %s is empty: set it by fnox -P HOSTNAME set %s, HOSTNAME the server's",
				in.name, i.Name, in.name)
		}
	}
	if err := i.removeDir(ctx); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, i.removeDir(context.WithoutCancel(ctx))) }()
	if _, err := i.M.RunRoot(ctx, "mkdir", "-m", "700", "--", RunDir); err != nil {
		return fmt.Errorf("cannot make %s: %w", RunDir, err)
	}
	base := path.Join(RunDir, i.Name)
	if err := i.M.WriteRootFile(base+".p12", p.P12, 0o600); err != nil {
		return fmt.Errorf("cannot write the profile's .p12: %w", err)
	}
	if err := i.M.WriteRootFile(base+".sswan", p.Sswan, 0o600); err != nil {
		return fmt.Errorf("cannot write the profile's .sswan: %w", err)
	}
	args := ikewardinstall.Args(base, i.DNS, i.Domains, i.Floors)
	if i.DryRun {
		args = append(args, "--dry-run")
	}
	out, err := i.M.RunRootInput(ctx, p.Password, ikewardinstall.Binary, args...)
	_, _ = i.Out.Write(out)
	if err != nil {
		return fmt.Errorf("ikeward install of %s's profile: %w: mend what it names, in the server's values or "+
			"its secrets, and run ws macos ikeward install again", i.Name, err)
	}
	return nil
}

// removeDir removes RunDir and what it holds, as root.
func (i Install) removeDir(ctx context.Context) error {
	if _, err := i.M.RunRoot(ctx, "rm", "-rf", "--", RunDir); err != nil {
		return fmt.Errorf("cannot remove %s, which holds the profile's files: %w: remove it by sudo rm -rf -- %s",
			RunDir, err, RunDir)
	}
	return nil
}
