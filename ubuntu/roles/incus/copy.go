package incus

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
)

// sumScript prints the SHA-256 of the file $1, and exits with missing where the instance lacks it.
const sumScript = `test -e "$1" || exit 3; sha256sum -- "$1"`

// holds reports whether the instance holds its copy of path as the host's. The script reads the copy
// with args, and same compares what it printed. A copy that is missing is not held, so its push is
// due.
func (e Exec) holds(ctx context.Context, w Work, path string, same func(out []byte) (bool, error), script string, args ...string) (bool, error) {
	out, err := e.Script(ctx, w, script, args...)
	switch {
	case errors.Is(err, errMissing):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("the read of %s: %w", path, err)
	}
	return same(out)
}

// HoldsFile reports whether the instance holds a file at path whose SHA-256, in hex, is sum.
func (e Exec) HoldsFile(ctx context.Context, path, sum string) (bool, error) {
	return e.holds(ctx, Probe, path, func(out []byte) (bool, error) {
		have, _, _ := strings.Cut(string(out), " ")
		return have == sum, nil
	}, sumScript, path)
}

// HoldsOtherWS reports whether the guest runs and holds another ws than the host's, which a push
// replaces. A guest with none yet holds no other.
func (e Exec) HoldsOtherWS(ctx context.Context) (bool, error) {
	if up, err := e.Runs(ctx); err != nil || !up {
		return false, err
	}
	host, err := e.M.ReadFile(wsInGuest)
	if err != nil {
		return false, err
	}
	return e.holds(ctx, Read, wsInGuest, func(out []byte) (bool, error) {
		have, _, _ := strings.Cut(string(out), " ")
		return have != fmt.Sprintf("%x", sha256.Sum256(host)), nil
	}, sumScript, wsInGuest)
}

// PushFile pushes the host's file from to the path to in the instance, as root's with mode. It
// writes beside to, as writeScript does, then moves over it, so a command there finds one file
// whole.
func (e Exec) PushFile(ctx context.Context, from, to, mode string) error {
	return e.within(ctx, Push, func(ctx context.Context) error {
		beside := to + ".ws-new"
		if _, err := e.M.Run(ctx, "incus", "file", "push", "--create-dirs", "--uid", "0", "--gid", "0", "--mode", mode,
			from, e.Name+beside); err != nil {
			return err
		}
		if _, err := e.stream(ctx, Push, "mv", "-f", "--", beside, to); err != nil {
			return fmt.Errorf("the move of %s over %s: %w", beside, to, err)
		}
		return nil
	})
}
