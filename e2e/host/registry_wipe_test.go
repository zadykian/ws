package host

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// mirrorsDir is the mount that holds each mirror's data, and mirrorsDataset its ZFS dataset.
	mirrorsDir     = "/var/lib/registry/mirrors"
	mirrorsDataset = "ws/registry/mirrors"
	// wipeBound bounds a run of the registry's wipe.
	wipeBound = 2 * time.Minute
	// fillBound bounds the noise that fills a dataset past its mark, some GiB.
	fillBound = 5 * time.Minute
)

// mirrorsWipe checks that the wipe's unit empties the mirrors' dataset past its mark alone. It comes
// after the mirrors' cases, whose pulls it reads (.github/workflows/host.md#the-registry-cases).
func mirrorsWipe(t *testing.T) {
	e2e.Check(t, "the wipe's timer is enabled", ran("systemctl", "is-enabled", "--quiet", "ws-registry-wipe.timer"))
	e2e.Must(t, "a run of the wipe under the mark keeps a mirror's data", keptUnderTheMark)
	// A dataset past the mark is emptied whole. The mount stays, and each mirror answers again.
	e2e.Must(t, "the wipe empties the mirrors' dataset past the mark", wipedPastTheMark)
	e2e.Check(t, "each mirror answers again", func(ctx context.Context) error {
		for i := range registryMirrors {
			if err := e2e.Poll(ctx, registryUpBound, e2e.Step, answers(14401+i)); err != nil {
				return err
			}
		}
		return nil
	})
}

// wipe runs the registry's wipe once.
func wipe(ctx context.Context) error {
	return e2e.Cmd{Args: []string{"systemctl", "start", "ws-registry-wipe.service"}, Bound: wipeBound}.Run(ctx).Exits(0)
}

// keptUnderTheMark finds a blob that ghcr.io's mirror stored for main's pull, and wants it there
// after a run of the wipe. The mirror's own answer would prove nothing, as it pulls a lost blob again.
func keptUnderTheMark(ctx context.Context) error {
	blob, err := text(ctx, "find", mirrorsDir+"/ghcr.io", "-type", "f", "-name", "data", "-size", "+0", "-print", "-quit")
	if err != nil {
		return err
	}
	if blob == "" {
		return errors.New("ghcr.io's mirror holds no blob of main's pull")
	}
	if err := wipe(ctx); err != nil {
		return err
	}
	return ran("test", "-s", blob)(ctx)
}

// pastMark holds where ZFS counts the bytes that the mirrors' dataset refers to past 80% of its
// refquota.
func pastMark(ctx context.Context) error {
	got, err := text(ctx, "zfs", "get", "-Hp", "-o", "value", "referenced,refquota", mirrorsDataset)
	if err != nil {
		return err
	}
	fields := strings.Fields(got)
	if len(fields) != 2 {
		return fmt.Errorf("zfs gave %q, want the referenced bytes and the refquota", got)
	}
	held, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return err
	}
	quota, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return err
	}
	if held*100 <= quota*80 {
		return fmt.Errorf("%s refers to %d bytes, want more than 80%% of its refquota %d", mirrorsDataset, held, quota)
	}
	return nil
}

// wipedPastTheMark writes noise to 82% of the mirrors' refquota, past the mark, and runs the wipe's
// unit, which must empty the mount. The refquota is a share of the pool, 5% by default.
func wipedPastTheMark(ctx context.Context) error {
	got, err := text(ctx, "zfs", "get", "-Hp", "-o", "value", "refquota", mirrorsDataset)
	if err != nil {
		return err
	}
	quota, err := strconv.ParseInt(got, 10, 64)
	if err != nil {
		return fmt.Errorf("the refquota of %s: %w", mirrorsDataset, err)
	}
	fill := e2e.Cmd{Args: []string{"dd", "if=/dev/urandom", "of=" + mirrorsDir + "/filler", "bs=1M",
		"count=" + strconv.FormatInt(quota*82/100/mib, 10), "status=none"}, Bound: fillBound}
	if err := fill.Run(ctx).Exits(0); err != nil {
		return err
	}
	if err := e2e.Poll(ctx, 30*time.Second, e2e.Step, pastMark); err != nil {
		return err
	}
	if err := wipe(ctx); err != nil {
		return err
	}
	if err := empty("find", mirrorsDir, "-mindepth", "1", "-maxdepth", "1")(ctx); err != nil {
		return fmt.Errorf("the wipe left %s full: %w", mirrorsDir, err)
	}
	return printing("zfs", "findmnt", "-n", "-o", "FSTYPE", mirrorsDir)(ctx)
}
