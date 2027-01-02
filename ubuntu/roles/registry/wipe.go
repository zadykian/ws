package registry

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

// Threshold is the percent of a dataset's quota that it may hold before the wipe empties it.
const Threshold = 80

// freeTries and freeDelay bound the wait for a wiped dataset's space. ZFS frees a removed file's
// blocks over the transaction groups after the removal, and a write meanwhile exceeds the refquota.
const (
	freeTries = 60
	freeDelay = time.Second
)

// Target is the dataset that the wipe watches: its mount, and the units that write to it.
type Target struct {
	Dataset string
	Mount   string
	Units   []string
}

// TargetOf returns the mirrors' dataset, with the unit of each mirror that file holds. A mirror's
// data is never wiped alone: the dataset is the unit of space.
func TargetOf(file values.Mirrors) Target {
	t := Target{Dataset: handles.Pool + "/" + Mirrors, Mount: MirrorsMount}
	for _, mir := range file.Mirror {
		t.Units = append(t.Units, Service(mir.Upstream))
	}
	return t
}

// Wipe empties the mirrors' dataset once it holds more than Threshold percent of its quota. The
// registry keeps no time of use, and its collect wants it read-only, so a full dataset goes whole
// and each mirror pulls again from its upstream.
type Wipe struct {
	M effect.Machine
	U effect.Units
	// Sleep waits d, or until ctx ends. Nil sleeps for real.
	Sleep func(ctx context.Context, d time.Duration) error
}

// Run wipes the target where it passes the mark, and leaves it otherwise. It stops the units first,
// as a registry keeps descriptors in memory, then empties the mount, which stays. It starts the
// units again once the dataset is under the mark, and even where the removal or the wait failed.
func (w Wipe) Run(ctx context.Context, out effect.Out, t Target) error {
	held, quota, err := w.read(ctx, t.Dataset)
	if err != nil {
		return err
	}
	if float64(held) <= float64(quota)*Threshold/100 {
		return nil
	}
	out.Say("%s holds %d of %d bytes, past %d%%: wiping it", t.Dataset, held, quota, Threshold)
	return w.empty(ctx, t)
}

// read returns the bytes that the dataset's files refer to, which its refquota limits, and the
// refquota. Its used would hold the reservation, which is the quota whole.
func (w Wipe) read(ctx context.Context, dataset string) (held, quota int64, err error) {
	got, err := w.M.Run(ctx, "zfs", "get", "-Hp", "-o", "value", "referenced,refquota", dataset)
	if err != nil {
		return 0, 0, fmt.Errorf("the dataset %s: %w", dataset, err)
	}
	f := strings.Fields(string(got))
	if len(f) == 2 {
		if held, err = strconv.ParseInt(f[0], 10, 64); err == nil {
			quota, err = strconv.ParseInt(f[1], 10, 64)
		}
	} else {
		err = fmt.Errorf("zfs printed %q", strings.TrimSpace(string(got)))
	}
	if err == nil && quota <= 0 {
		err = errors.New("it holds no refquota")
	}
	if err != nil {
		return 0, 0, fmt.Errorf("the dataset %s: %w", dataset, err)
	}
	return held, quota, nil
}

// empty stops the target's units, removes what is below its mount, waits for the space, and
// starts the units. A unit that failed to stop leaves the files, as its registry may still write
// them.
func (w Wipe) empty(ctx context.Context, t Target) error {
	var errs []error
	for _, name := range t.Units {
		errs = append(errs, w.U.Stop(ctx, name))
	}
	if errors.Join(errs...) == nil {
		if _, err := w.M.RunRoot(ctx, "find", t.Mount, "-mindepth", "1", "-delete"); err != nil {
			errs = append(errs, fmt.Errorf("emptying %s: %w", t.Mount, err))
		} else {
			errs = append(errs, w.freed(ctx, t.Dataset))
		}
	}
	for _, name := range t.Units {
		errs = append(errs, w.U.Start(ctx, name))
	}
	return errors.Join(errs...)
}

// freed reads the wiped dataset, freeDelay apart for freeTries reads at most, till the dataset
// holds no more than the mark (#2558).
func (w Wipe) freed(ctx context.Context, dataset string) error {
	var held, quota int64
	for try := range freeTries {
		if try > 0 {
			if err := w.sleep(ctx, freeDelay); err != nil {
				return err
			}
		}
		var err error
		if held, quota, err = w.read(ctx, dataset); err != nil {
			return err
		}
		if float64(held) <= float64(quota)*Threshold/100 {
			return nil
		}
	}
	return fmt.Errorf("%s holds %d of %d bytes after its wipe, past %d%%", dataset, held, quota, Threshold)
}

func (w Wipe) sleep(ctx context.Context, d time.Duration) error {
	if w.Sleep != nil {
		return w.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
