// Package kind holds ws's kinds, the resource types whose units a role's spec names, KIND/NAME. A
// unit is a step.Step, so that a run of units plans, applies and plans again as any step does. No
// role's word sits in a kind.
package kind

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/step"
)

// specFile is a role's spec, in the role's own directory.
const specFile = "units.toml.tmpl"

// unitName is a unit's name within its kind: a plain word, as a tool's package name holds it.
var unitName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// kindsOn holds the systems that each kind runs on, by its table's name in a spec. A kind of
// Linux's alone reads apt, dpkg, systemd, sysfs or /proc, which macOS lacks, so that there it would
// read in sync having done nothing. A new kind is an entry here.
var kindsOn = map[string][]System{
	"file": {Linux, MacOS}, "state": {Linux, MacOS}, "tree": {Linux, MacOS},
	"deb": {Linux}, "binary": {Linux}, "packages": {Linux}, "dkms": {Linux}, "service": {Linux},
	"guard": {Linux}, "keys": {Linux}, "compose": {Linux}, "credential": {Linux},
}

// Env is what a kind builds its units on. Its values fill the specs and their templates.
type Env struct {
	M      effect.Machine
	U      effect.Units
	Out    effect.Out
	Data   any
	System System
	// Side is the side that ws unit serves, which a unit's side fact names. A unit of another side
	// is left out of the load. Empty is a machine with no sides.
	Side string
	// Self is the path of the ws that runs the units. A spec names it by self to run a command of
	// ws by that ws, wherever its file is.
	Self string
	// User is the account that ws runs as on the Mac, where a run state's command of that user
	// needs no sudo. Empty on the server, which runs as root.
	User string
	// Hidden names the variables of the run's env that M drops from every command, as they may hold
	// a secret's value. A run state, a guard or a has whose program is Self gets them (handTo).
	// They are mise's inputs, which envvar reads from the run's env.
	Hidden []string
	// LookupEnv reads the run's env, and tells a variable set but empty from one the run never set.
	// Nil reads none.
	LookupEnv func(string) (string, bool)
	// ToolsFiles are the mise files of a role on this side, as mise.toml and mise.guest.toml, beside
	// its spec. The spec func tool reads their [tools]. None fails a spec that calls tool.
	ToolsFiles []string
}

// Unit is one unit of a spec: its name, KIND/NAME, and the step that sets it up.
type Unit struct {
	Name string
	Step step.Step
	// running is set for a service whose run is "running", which RunningServices reads.
	running *runningService
	// compose is set for a compose unit, which ComposeFaults reads.
	compose *runningProject
	// reboot is set for a reboot state, which RebootOf reads.
	reboot *RebootFacts
}

// UnknownUnit is a name that no spec holds, which a caller takes for a usage error.
type UnknownUnit struct{ Name string }

func (u *UnknownUnit) Error() string { return fmt.Sprintf("no unit %q", u.Name) }

// Load reads each role's spec, fills it with e.Data, and returns its units in the order they run.
// The kinds check their fields here, and a unit makes its resources as it plans, where its when
// holds. A unit in two specs, an after that no spec holds, or a loop, fails the load.
func Load(e Env, specs fs.FS) ([]Unit, error) {
	files, err := fs.Glob(specs, "*/"+specFile)
	if err != nil {
		return nil, err
	}
	all := map[string]unitKind{}
	where := map[string]string{}
	for _, f := range files {
		text, err := fs.ReadFile(specs, f)
		if err != nil {
			return nil, err
		}
		s, err := parse(e, specs, f, text)
		if err != nil {
			return nil, err
		}
		for name, k := range s.units() {
			if err := k.condition().check(); err != nil {
				return nil, fmt.Errorf("%s: unit %s: %w", f, name, err)
			}
			if !k.condition().onSide(e.Side) {
				continue
			}
			kind, n, _ := strings.Cut(name, "/")
			if !unitName.MatchString(n) {
				return nil, fmt.Errorf("%s: unit %s: a name takes letters, digits, '.', '_' and '-'", f, name)
			}
			if !slices.Contains(kindsOn[kind], e.System) {
				return nil, fmt.Errorf("%s: unit %s: the kind %s does not run on %s", f, name, kind, e.System)
			}
			if other, twice := where[name]; twice {
				return nil, fmt.Errorf("%s: unit %s is in %s too", f, name, other)
			}
			all[name], where[name] = k, f
		}
	}
	order, err := ordered(all)
	if err != nil {
		return nil, err
	}
	units := make([]Unit, 0, len(order))
	for _, name := range order {
		k := all[name]
		// A credential's file takes the unit's own name.
		if n, ok := k.(interface{ named(string) unitKind }); ok {
			_, own, _ := strings.Cut(name, "/")
			k = n.named(own)
		}
		dir, err := fs.Sub(specs, path.Dir(where[name]))
		if err != nil {
			return nil, err
		}
		parts, err := k.parts(e, dir)
		if err != nil {
			return nil, fmt.Errorf("%s: unit %s: %w", where[name], name, err)
		}
		parts = k.condition().gate(e, name, parts)
		u := Unit{Name: name, Step: resource.Lazy{Title: name, After: k.waits(), Parts: parts}}
		if svc, ok := k.(serviceSpec); ok && svc.Run == "running" {
			u.running = &runningService{unit: svc.Unit, when: svc.condition(), env: e}
		}
		if c, ok := k.(composeSpec); ok {
			u.compose = &runningProject{project: c.resource(e), when: c.condition(), env: e}
		}
		if s, ok := k.(stateSpec); ok && s.Reboot != nil {
			u.reboot = &RebootFacts{Module: s.Reboot.Module, Package: s.Reboot.Package, When: s.condition()}
		}
		units = append(units, u)
	}
	return units, nil
}

// Closure returns the named units and those they wait on, in the order of units. A name that no
// unit has is an *UnknownUnit.
func Closure(units []Unit, names []string) ([]Unit, error) {
	byName := map[string]Unit{}
	for _, u := range units {
		byName[u.Name] = u
	}
	want := map[string]bool{}
	for _, n := range names {
		u, ok := byName[n]
		if !ok {
			return nil, &UnknownUnit{n}
		}
		for !want[u.Name] {
			want[u.Name] = true
			if u, ok = byName[u.Step.WaitsOn()]; !ok {
				break
			}
		}
	}
	var out []Unit
	for _, u := range units {
		if want[u.Name] {
			out = append(out, u)
		}
	}
	return out, nil
}

// Names returns the units' names, in order.
func Names(units []Unit) []string {
	names := make([]string, 0, len(units))
	for _, u := range units {
		names = append(names, u.Name)
	}
	return names
}

// Steps returns the units' steps, in order.
func Steps(units []Unit) []step.Step {
	steps := make([]step.Step, 0, len(units))
	for _, u := range units {
		steps = append(steps, u.Step)
	}
	return steps
}
