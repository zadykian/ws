// Package rolestest holds what the unit tests of the roles share: their specs, loaded on a fake
// machine with root's account, and a unit's plan. Units gives the specs a guest's values, which
// suit a host's role that reads none, and HostUnits the host's. A failure names the call that made
// it, as no test function hides a frame.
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
	return load(t, "rolestest.Units", specs, v, "")
}

// HostUnits loads specs as Units does, on the host's side, with the host's default values.
func HostUnits(t testing.TB, specs fs.FS) (*effecttest.Machine, []kind.Unit) {
	return load(t, "rolestest.HostUnits", specs, values.DefaultHost(), "host")
}

// load loads specs with data, for side, on a machine that knows root's account. A failure names
// call.
func load(t testing.TB, call string, specs fs.FS, data any, side string) (*effecttest.Machine, []kind.Unit) {
	m := effecttest.NewMachine()
	m.Results["getent passwd root"] = effecttest.Result{Out: []byte("root:x:0:0:root:/root:/bin/bash\n")}
	// A spec's tool reads its role's mise files on the side: mise.toml, and a guest's
	// mise.guest.toml or a host's mise.host.toml.
	tools := []string{"mise.toml", "mise.guest.toml"}
	if side == "host" {
		tools[1] = "mise.host.toml"
	}
	e := kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: data, Side: side, Self: Self, ToolsFiles: tools}
	us, err := kind.Load(e, specs)
	if err != nil {
		t.Fatalf("%s: %v", call, err)
	}
	return m, us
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
