package kind

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/apt"
)

// moduleName is a kernel module's name, as /sys/module lists it: no path.
var moduleName = regexp.MustCompile(`^[a-z0-9_]+$`)

// rebootState notes a reboot that a package's module needs: a module that the kernel loads at
// boot alone, as a driver that a running display holds. While the module's version in force is not
// the package's, each run says so, with Hint after. It plans nothing.
type rebootState struct {
	// Module is the kernel module, as /sys/module lists it, whose version in force must be the
	// package's upstream version, without the epoch or the revision.
	Module string `toml:"module"`
	// Package is the package that ships Module. A package not installed says nothing.
	Package string `toml:"package"`
	// Hint follows the line that says a reboot is due.
	Hint string `toml:"hint"`
}

func (s rebootState) resource(e Env) (resource.Resource, error) {
	if !moduleName.MatchString(s.Module) {
		return nil, fmt.Errorf("module %q is no kernel module's name", s.Module)
	}
	if !aptName.MatchString(s.Package) || strings.Contains(s.Package, "=") {
		return nil, fmt.Errorf("package %q is no package's name", s.Package)
	}
	return reboot{m: e.M, out: e.Out, s: s}, nil
}

// reboot is a reboot state's resource.
type reboot struct {
	m   effect.Machine
	out effect.Out
	s   rebootState
}

// Plan warns while the reboot is due, with the hint.
func (r reboot) Plan(ctx context.Context) ([]resource.Change, error) {
	due, err := RebootDue(ctx, r.m, r.s.Module, r.s.Package)
	if err != nil {
		return nil, err
	}
	if due != "" {
		// Warn, as a write plans again after it applies, and the lines say a warning once.
		r.out.Warn("%s", strings.TrimSpace(due+" "+r.s.Hint))
	}
	return nil, nil
}

// RebootFacts are what the spec gives a reboot state, for a command that asks RebootDue and Off
// itself.
type RebootFacts struct {
	Module, Package string
	When            map[string]string
}

// RebootOf returns the facts of the reboot state that units hold as name, KIND/NAME.
func RebootOf(units []Unit, name string) (RebootFacts, error) {
	for _, u := range units {
		if u.Name == name && u.reboot != nil {
			return *u.reboot, nil
		}
	}
	return RebootFacts{}, fmt.Errorf("the specs hold no reboot state %q", name)
}

// RebootDue says that a reboot must load the module at the version of the package pkg, which ships
// it. It returns "" where the kernel runs that version, or where pkg is not installed, as in a dry
// run before its install.
func RebootDue(ctx context.Context, m effect.Machine, module, pkg string) (string, error) {
	states, err := apt.PackageStates(ctx, m, pkg)
	if err != nil || !states[pkg].Installed() {
		return "", err
	}
	loaded, err := m.ReadFile("/sys/module/" + module + "/version")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	held := upstream(states[pkg].Version)
	running := cmp.Or(strings.TrimSpace(string(loaded)), "none")
	if running == held {
		return "", nil
	}
	return fmt.Sprintf("the kernel runs the module %s at %s, and %s holds %s. Reboot to load it.",
		module, running, pkg, held), nil
}

// upstream is the upstream part of a Debian version, as a module gives its own: the epoch N: and
// the revision after the last dash dropped.
func upstream(version string) string {
	if _, rest, ok := strings.Cut(version, ":"); ok {
		version = rest
	}
	if i := strings.LastIndex(version, "-"); i >= 0 {
		version = version[:i]
	}
	return version
}
