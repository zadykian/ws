package registry

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

// Threshold is the percent of a dataset's quota that it may hold before the wipe empties it.
const Threshold = 80

// Target is a registry dataset that the wipe watches: its mount, and the units that write to it.
type Target struct {
	Dataset string
	Mount   string
	Units   []string
}

// Targets returns the mirrors' dataset, with the unit of each mirror that file holds, and the build
// cache's, with its unit. A mirror's data is never wiped alone: the dataset is the unit of space.
func Targets(file values.Mirrors) []Target {
	mirrors := Target{Dataset: handles.Pool + "/" + Mirrors, Mount: MirrorsMount}
	for _, mir := range file.Mirror {
		mirrors.Units = append(mirrors.Units, Service(mir.Upstream))
	}
	return []Target{mirrors, {Dataset: handles.Pool + "/" + Cache, Mount: CacheMount, Units: []string{Service(CacheName)}}}
}

// Wipe empties each registry dataset that holds more than Threshold percent of its quota. The
// registry keeps no time of use, and its collect wants it read-only, so a full dataset goes whole
// and the builds after it are cold.
type Wipe struct {
	M effect.Machine
	U effect.Units
}

// Run wipes the targets that pass the mark and leaves the others. It stops a target's units first,
// as a registry keeps descriptors in memory, then empties the mount, which stays, and starts the
// units again even where the removal failed.
func (w Wipe) Run(ctx context.Context, out effect.Out, targets []Target) error {
	var errs []error
	for _, t := range targets {
		held, quota, err := w.read(ctx, t.Dataset)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if float64(held) <= float64(quota)*Threshold/100 {
			continue
		}
		out.Say("%s holds %d of %d bytes, past %d%%: wiping it", t.Dataset, held, quota, Threshold)
		errs = append(errs, w.empty(ctx, t))
	}
	return errors.Join(errs...)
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

// empty stops the target's units, removes what is below its mount, and starts the units. A unit
// that failed to stop leaves the files, as its registry may still write them.
func (w Wipe) empty(ctx context.Context, t Target) error {
	var errs []error
	for _, name := range t.Units {
		errs = append(errs, w.U.Stop(ctx, name))
	}
	if errors.Join(errs...) == nil {
		if _, err := w.M.RunRoot(ctx, "find", t.Mount, "-mindepth", "1", "-delete"); err != nil {
			errs = append(errs, fmt.Errorf("emptying %s: %w", t.Mount, err))
		}
	}
	for _, name := range t.Units {
		errs = append(errs, w.U.Start(ctx, name))
	}
	return errors.Join(errs...)
}
