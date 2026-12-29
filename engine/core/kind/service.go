package kind

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/engine/core/resource/systemd"
)

// runs maps a service's run to systemd's: "" leaves the unit running or not.
var runs = map[string]systemd.Run{"": systemd.Leave, "running": systemd.Running, "stopped": systemd.Stopped,
	"triggered": systemd.Triggered}

// serviceSpec is a unit of the kind service: a systemd unit that ws owns, and the files that one
// restart covers. A change to any of them gives one restart, owed to the next run where this one
// fails. Two files of one service in two file units would restart it twice.
type serviceSpec struct {
	base
	// Unit is the systemd unit's name.
	Unit string `toml:"unit"`
	// Enabled makes Unit start at boot.
	Enabled bool `toml:"enabled"`
	// Disabled keeps Unit from starting at boot, where a spec turns it off by a value. With neither of
	// the two, a run leaves that as found. It suits a unit with an [Install] section alone: a disable
	// changes no other, and each run would plan it again.
	Disabled bool `toml:"disabled"`
	// Run is "running", "stopped" or "triggered", or "" to leave the unit as found.
	Run string `toml:"run"`
	// Reload reloads Unit in place of a restart.
	Reload bool `toml:"reload"`
	// Live is a command, run as root, that prints what the service runs with now. Where its output
	// is not Configured's, or nothing runs, the unit restarts, as after a run cut short before the
	// restart, or a change by hand. It goes with configured, and compares nothing until each file
	// of the unit exists.
	Live []string `toml:"live"`
	// Configured is a command, run as root, that prints what the service's files would load. A
	// command that fails counts as a difference. It goes with live.
	Configured []string `toml:"configured"`
	// File are the service's files, written in order before the unit, each with a file's own
	// fields but no line or link. One that goes, by absent or absent_when_empty, is removed after
	// the rest, so that a file never names one already gone. Where all go, the service is gone. It
	// stops and is disabled first, while its unit file still names its ExecStop. It takes no
	// enabled then, and run "stopped" or "" alone.
	File []filePart `toml:"file"`
}

func (s serviceSpec) parts(e Env, dir fs.FS) (func(context.Context) ([]resource.Resource, error), error) {
	if err := effect.CheckUnitName("unit", s.Unit); err != nil {
		return nil, err
	}
	run, ok := runs[s.Run]
	if !ok {
		return nil, fmt.Errorf(`run %q is none of "running", "stopped", "triggered" and ""`, s.Run)
	}
	if s.Enabled && s.Disabled {
		return nil, errors.New("a service is enabled or disabled, and never both")
	}
	if (len(s.Live) == 0) != (len(s.Configured) == 0) {
		return nil, errors.New("live goes with configured")
	}
	gone := s.gone()
	if gone && (s.Enabled || run != systemd.Leave && run != systemd.Stopped) {
		return nil, errors.New(`a service whose files are all absent takes no enabled, and run "stopped" or ""`)
	}
	var paths []string
	for i, f := range s.File {
		err := f.check(dir)
		if err == nil {
			err = f.checkService()
		}
		if err != nil {
			return nil, fmt.Errorf("file %d: %w", i+1, err)
		}
		if !f.Absent {
			paths = append(paths, f.Path)
		}
	}
	return func(ctx context.Context) ([]resource.Resource, error) {
		// A file goes after those the service writes, so that a run cut short, or a refused check,
		// never leaves a file that names one already gone.
		var all, removed, watch []resource.Resource
		for _, f := range s.File {
			b, err := f.resources(ctx, e, dir)
			if err != nil {
				return nil, err
			}
			if b.gone {
				removed = append(removed, b.all...)
			} else {
				all = addParts(all, b.all)
			}
			watch = append(watch, b.file)
		}
		all = append(all, removed...)
		if gone {
			// The stop and the disable come first, while the unit's file still names its ExecStop
			// and the links that [Install] made.
			unit := systemd.Unit{M: e.M, U: e.U, Name: s.Unit, Disabled: true, Run: systemd.Stopped}
			return append([]resource.Resource{unit}, all...), nil
		}
		if len(s.Live) > 0 {
			d := drift{m: e.M, live: s.Live, configured: s.Configured, files: paths}
			all, watch = append(all, d), append(watch, d)
		}
		return append(all, systemd.Unit{M: e.M, U: e.U, Name: s.Unit, Enabled: s.Enabled, Disabled: s.Disabled, Run: run,
			Reload: s.Reload, Watch: watch}), nil
	}, nil
}

// runningService is the systemd unit of a service whose run is "running", with the when that
// decides whether the machine runs it.
type runningService struct {
	unit string
	when when
	env  Env
}

// RunningServices returns the systemd units that the services of units keep running, a timer or a
// socket included, in run order and each once. A service whose when is off on the machine is left
// out, as a run sets it up nowhere there.
func RunningServices(ctx context.Context, units []Unit) ([]string, error) {
	var names []string
	for _, u := range units {
		r := u.running
		if r == nil || slices.Contains(names, r.unit) {
			continue
		}
		why, err := r.when.off(ctx, r.env)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", u.Name, err)
		}
		if why == "" {
			names = append(names, r.unit)
		}
	}
	return names, nil
}

// gone reports whether every file of the service goes, which takes the service off the machine.
func (s serviceSpec) gone() bool {
	return len(s.File) > 0 && !slices.ContainsFunc(s.File, func(f filePart) bool { return !f.Absent })
}

// addParts appends parts to all, less a directory that all makes already: two files of one new
// directory plan its creation both, and the second would find it made.
func addParts(all, parts []resource.Resource) []resource.Resource {
	for _, p := range parts {
		if d, ok := p.(file.Dir); ok && slices.ContainsFunc(all, func(r resource.Resource) bool {
			made, ok := r.(file.Dir)
			return ok && made.Path == d.Path
		}) {
			continue
		}
		all = append(all, p)
	}
	return all
}
