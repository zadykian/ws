// Package rolestest holds what the unit tests of the roles share: their specs, loaded on a fake
// machine with root's account, and a unit's plan. Units gives the specs a guest's values, which
// suit a host's role that reads none, HostUnits the host's, and UnitsOn the test's own. A failure
// names the call that made it, as no test function hides a frame.
package rolestest

import (
	"io/fs"
	"os"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/values"
)

// Self is the path of ws that a unit's command names.
const Self = "/usr/local/bin/ws"

// Specs reads the roles' files of the names, each ROLE/PATH, from a test in a role's directory. A
// test adds a stand-in for a spec whose units its own wait on.
func Specs(t testing.TB, names ...string) fstest.MapFS {
	roles, fsys := os.DirFS(".."), fstest.MapFS{}
	for _, name := range names {
		text, err := fs.ReadFile(roles, name)
		if err != nil {
			t.Fatalf("rolestest.Specs: %v", err)
		}
		fsys[name] = &fstest.MapFile{Data: text}
	}
	return fsys
}

// Units loads specs, in their order, on a machine that knows root's account, with the values of
// an empty file.
func Units(t testing.TB, specs fs.FS) (*effecttest.Machine, []kind.Unit) {
	v, err := values.Parse(nil)
	if err != nil {
		t.Fatalf("rolestest.Units: %v", err)
	}
	m := effecttest.NewMachine()
	return m, load(t, "rolestest.Units", m, kind.Env{Data: v}, specs)
}

// HostUnits loads specs as Units does, on the host's side, with the host's default values.
func HostUnits(t testing.TB, specs fs.FS) (*effecttest.Machine, []kind.Unit) {
	m := effecttest.NewMachine()
	return m, load(t, "rolestest.HostUnits", m, kind.Env{Data: values.DefaultHost(), Side: "host"}, specs)
}

// UnitsOn loads specs as Units does, on m, which the test has prepared, with the values of e. A
// test gives e a side, a U, an Out or the run's inputs too, where it needs its own. Each load of an
// e with no U gets a new systemd.
func UnitsOn(t testing.TB, m *effecttest.Machine, e kind.Env, specs fs.FS) []kind.Unit {
	return load(t, "rolestest.UnitsOn", m, e, specs)
}

// load loads specs by e on m, which it gives root's account. A failure names call.
func load(t testing.TB, call string, m *effecttest.Machine, e kind.Env, specs fs.FS) []kind.Unit {
	m.Results["getent passwd root"] = effecttest.Result{Out: []byte("root:x:0:0:root:/root:/bin/bash\n")}
	e.M, e.Self = m, Self
	if e.U == nil {
		e.U = &effecttest.Units{}
	}
	if e.Out == nil {
		e.Out = &effecttest.Out{}
	}
	// A spec's tool reads its role's mise files on the side: mise.toml, and a guest's
	// mise.guest.toml or a host's mise.host.toml.
	e.ToolsFiles = []string{"mise.toml", "mise.guest.toml"}
	if e.Side == "host" {
		e.ToolsFiles[1] = "mise.host.toml"
	}
	us, err := kind.Load(e, specs)
	if err != nil {
		t.Fatalf("%s: %v", call, err)
	}
	return us
}

// Unit returns the unit of the name in us.
func Unit(t testing.TB, us []kind.Unit, name string) kind.Unit {
	i := slices.IndexFunc(us, func(u kind.Unit) bool { return u.Name == name })
	if i < 0 {
		t.Fatalf("rolestest.Unit: no unit %s in %q", name, kind.Names(us))
	}
	return us[i]
}

// Plan plans u on its machine as it stands.
func Plan(t testing.TB, u kind.Unit) step.Plan {
	p, err := u.Step.Plan(t.Context())
	if err != nil {
		t.Fatalf("rolestest.Plan: %s: %v", u.Name, err)
	}
	return p
}

// Changes returns the headlines of u's plan.
func Changes(t testing.TB, u kind.Unit) []string {
	var got []string
	for _, c := range Plan(t, u).Changes {
		got = append(got, step.Headline(c))
	}
	return got
}

// Apply plans and applies each unit of us once, in order. step.Run plans a unit again once it has
// applied it, which fails where a fake command answers alike whatever a file holds.
func Apply(t testing.TB, us ...kind.Unit) {
	for _, u := range us {
		if err := u.Step.Apply(t.Context(), Plan(t, u)); err != nil {
			t.Fatalf("rolestest.Apply: %s: %v", u.Name, err)
		}
	}
}
