package host

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// The real machine's check 15: where no secret stays. The host holds none of the files that ws
// wrote its secrets to before the secrets task, and review, as main, holds no value that the host
// sealed.

// heldFiles checks that the host holds none of the files of old.
func heldFiles(t *testing.T) {
	t.Helper()
	for _, file := range []string{"/etc/ws/git-tokens.toml", "/etc/ws/gh-token", "/etc/ws/env"} {
		e2e.Check(t, "15 the host holds no "+file, secretsGone(file))
	}
}

// reviewScan runs e2e/guest's TestScan in review, as mainScan does in main, and removes the binary.
func (w *secretsWork) reviewScan(ctx context.Context) error {
	in := func(args ...string) []string { return append([]string{"incus", "exec", "review", "--"}, args...) }
	if err := e2e.Run(ctx, "incus", "file", "push", "--mode", "0700", *secretsGuest, "review"+secretsInMain).Exits(0); err != nil {
		return err
	}
	since := strconv.FormatInt(w.start.Unix(), 10)
	scanned := e2e.Cmd{
		Args: in(secretsInMain, "-e2e", "-test.v", "-test.run", "^TestScan$", "-test.timeout",
			secretsScanBound.String(), "-since", since),
		Bound: secretsScanBound + time.Minute,
		Stdin: strings.NewReader(strings.Join(w.all(), "\n") + "\n"),
		Show:  os.Stdout,
	}.Run(ctx).Exits(0)
	return errors.Join(scanned, e2e.Run(ctx, in("rm", "-f", secretsInMain)...).Exits(0))
}
