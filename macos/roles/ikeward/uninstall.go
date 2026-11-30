package ikeward

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/ikewardinstall"
)

// ConfDir holds ikeward's profile, which its install writes and its uninstall removes.
const ConfDir = "/etc/ikeward"

// RecordsDir holds ikeward's records and settings, which its uninstall removes after ConfDir.
const RecordsDir = "/var/db/ikeward"

// Uninstall takes ikeward's profile off the Mac. Off's steps go first, as ikeward's own uninstall
// would leave the daemons' yield. Where ConfDir and RecordsDir are both missing, nothing is
// installed, and it calls no sudo. Its errors name again, the command that runs it all again.
func (s Switch) Uninstall(ctx context.Context, again string) error {
	left, err := Installed(s.M)
	if err != nil {
		return err
	}
	if !left {
		_, err := fmt.Fprintf(s.Out, "ikeward holds no profile, as %s and %s are missing: uninstall changes nothing\n",
			ConfDir, RecordsDir)
		return err
	}
	if err := s.off(ctx, again); err != nil {
		return err
	}
	if err := s.M.Pass(ctx, true, ikewardinstall.Binary, "uninstall"); err != nil {
		return fmt.Errorf("ikeward uninstall: %w: run %s again", err, again)
	}
	return nil
}

// Installed reports whether ikeward holds a profile, or what a failed uninstall left: ConfDir or
// RecordsDir stands. It reads as the user, and calls no sudo.
func Installed(m effect.Machine) (bool, error) {
	left := false
	for _, dir := range []string{ConfDir, RecordsDir} {
		if _, err := m.Stat(dir); err == nil {
			left = true
		} else if !errors.Is(err, fs.ErrNotExist) {
			return false, fmt.Errorf("cannot stat %s: %w", dir, err)
		}
	}
	return left, nil
}
