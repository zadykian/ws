package host

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// reviewScan is the real machine's check 15, where no secret stays: review, as main, holds no value
// that the host sealed. It runs e2e/guest's TestScan in review, as mainScan does in main, and
// removes the binary.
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
