package ikeward

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/zadykian/ws/internal/ikewardinstall"
)

// ConfDir holds ikeward's profile, which its install writes and its uninstall removes.
const ConfDir = "/etc/ikeward"

// Uninstall takes ikeward's profile off the Mac. Off's steps go first, as ikeward's own uninstall
// would leave the daemons' yield. Where ConfDir is missing, nothing is installed, and it calls no
// sudo. Its errors name again, the command that runs it all again.
func (s Switch) Uninstall(ctx context.Context, again string) error {
	if _, err := s.M.Stat(ConfDir); errors.Is(err, fs.ErrNotExist) {
		_, err = fmt.Fprintf(s.Out, "ikeward holds no profile, as %s is missing: uninstall changes nothing\n", ConfDir)
		return err
	} else if err != nil {
		return fmt.Errorf("cannot stat %s: %w", ConfDir, err)
	}
	if err := s.off(ctx, again); err != nil {
		return err
	}
	if err := s.M.Pass(ctx, true, ikewardinstall.Binary, "uninstall"); err != nil {
		return fmt.Errorf("ikeward uninstall: %w: run %s again", err, again)
	}
	return nil
}
