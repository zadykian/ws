package ikeward

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/zadykian/ws/internal/ikewardinstall"
)

// Ready refuses an install while the VPN is not off, before the secrets are read. An install while
// on drops each floor that the new settings lack, a daemon's reject at its yield among them. A dry
// run changes nothing, and passes.
func (i Install) Ready(ctx context.Context) error {
	if i.DryRun {
		return nil
	}
	if _, err := i.M.Stat(ConfDir); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("cannot stat %s: %w", ConfDir, err)
	}
	out, err := i.M.RunRoot(ctx, ikewardinstall.Binary, "status")
	// A Ctrl-C at sudo's prompt ends the call with sudo's 1 or a kill: no status of the VPN's.
	if cerr := ctx.Err(); cerr != nil {
		return cerr
	}
	switch code := exitOf(err); code {
	case 0:
		return errors.New("ikeward's VPN is on, so its install would start charon again and drop each floor " +
			"that the values no longer name, though a tunnel daemon yields it: run ws macos ikeward off, then " +
			"install, then on")
	case statusOff:
	default:
		_, _ = i.Out.Write(out)
		return fmt.Errorf("ikeward status: %w: the VPN is not off: run ws macos ikeward off, then install", err)
	}
	ys, err := Switch{M: i.M}.yields(ctx)
	if err != nil {
		return err
	}
	if len(ys.nets) > 0 {
		return fmt.Errorf("the tunnel daemon of %s yields %s still, though ikeward is off: run ws macos "+
			"ikeward off, then install", ys.nets[0].name, ys.nets[0].nets)
	}
	return nil
}

// exitOf is the exit status of a command that ended in err: 0 where err is nil, and -1 where it
// did not exit by itself.
func exitOf(err error) int {
	var exit interface{ ExitCode() int }
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		return exit.ExitCode()
	}
	return -1
}
