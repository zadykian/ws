package vpn

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
)

const (
	// Wait is how long install waits for the approval in System Settings.
	Wait = 5 * time.Minute
	poll = 2 * time.Second
	// Again is the command that runs the install again.
	Again = "ws macos vpn install"
)

// Install installs the profile of Network on the Mac, by the maintainer's approval in System
// Settings, as macOS 11 and later refuse profiles install.
type Install struct {
	M   effect.Machine
	Out io.Writer
	// In takes the maintainer's Return where a profile stands already, as the list cannot show
	// its replacement.
	In io.Reader
	// TmpDir is the user's $TMPDIR, which only the user may read.
	TmpDir string
	Network
	// Sleep waits between the reads of the profiles, and fails where ctx ends. Nil means a timer.
	Sleep func(ctx context.Context, d time.Duration) error
	// Now is the wait's clock. Nil means time.Now.
	Now func() time.Time
}

// Run builds the profile, writes it in a directory of the user's alone, and opens it, which hands
// it to System Settings. It waits for the approval, and removes the file whatever it returns.
func (i Install) Run(ctx context.Context, s Secrets) error {
	if !path.IsAbs(i.TmpDir) {
		return errors.New("TMPDIR is not set to a directory of yours: run it in the Mac's Terminal, where macOS sets it")
	}
	profile, password, err := Build(i.Network, s)
	if err != nil {
		return err
	}
	seen, err := Present(ctx, i.M)
	if err != nil {
		return err
	}
	stood := seen.Holds(i.Name)
	dir := path.Join(i.TmpDir, "ws-vpn")
	file := effect.SecretFile{Name: i.Name + ".mobileconfig", Data: profile}
	return effect.WithUserSecretDir(ctx, i.M, dir, []effect.SecretFile{file}, func() error {
		if _, err := i.M.Run(ctx, "open", path.Join(dir, file.Name)); err != nil {
			return fmt.Errorf("cannot open the profile: %w: run %s again", err, Again)
		}
		_, _ = fmt.Fprintf(i.Out, "The profile %s waits in System Settings › General › Device Management. Open "+
			"it, press Install, and give your password, then this one-time password of its key:\n\n    %s\n\n",
			Identifier(i.Name), password)
		if stood {
			return i.waitReturn(ctx)
		}
		return i.waitShown(ctx)
	})
}

// waitShown reads the profiles until the profile shows, the context ends or Wait passes.
func (i Install) waitShown(ctx context.Context) error {
	now, sleep := i.Now, i.Sleep
	if now == nil {
		now = time.Now
	}
	if sleep == nil {
		sleep = timer
	}
	_, _ = fmt.Fprintf(i.Out, "waiting %v at most for the approval, or press Ctrl-C to stop\n", Wait)
	start := now()
	for {
		seen, err := Present(ctx, i.M)
		if err != nil {
			return err
		}
		if seen.Holds(i.Name) {
			_, err := fmt.Fprintf(i.Out, "installed %s, the VPN %q\n", Identifier(i.Name), Service(i.Name))
			return err
		}
		if now().Sub(start) >= Wait {
			return fmt.Errorf("%s has not shown in %v: approve it in System Settings with the password above, "+
				"or run %s again", Identifier(i.Name), Wait, Again)
		}
		if err := sleep(ctx, poll); err != nil {
			return fmt.Errorf("stopped before the approval of %s: %w", Identifier(i.Name), err)
		}
	}
}

// waitReturn waits for the maintainer's Return, as the profiles list shows the old profile and the
// new one alike.
func (i Install) waitReturn(ctx context.Context) error {
	_, _ = fmt.Fprintf(i.Out, "%s stands already, and the approval replaces it: press Return once System "+
		"Settings shows it installed again, or Ctrl-C to stop\n", Identifier(i.Name))
	read := make(chan error, 1)
	go func() {
		_, err := bufio.NewReader(i.In).ReadString('\n')
		read <- err
	}()
	select {
	case <-ctx.Done():
		return fmt.Errorf("stopped before the approval of %s: %w", Identifier(i.Name), ctx.Err())
	case err := <-read:
		if err != nil {
			return fmt.Errorf("no Return came before the input ended: approve %s in System Settings with the "+
				"password above, or run %s again", Identifier(i.Name), Again)
		}
	}
	_, err := fmt.Fprintf(i.Out, "installed %s, the VPN %q\n", Identifier(i.Name), Service(i.Name))
	return err
}

func timer(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
