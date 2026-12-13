// Package rolestest holds what the unit tests of the roles share: their specs, loaded on a fake
// machine with root's account, and a unit's plan. The specs take a guest's values, which suit a
// host's role that reads none. A failure names the call that made it, as no test function hides a
// frame.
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
	m.Results["getent passwd root"] = effecttest.Result{Out: []byte("root:x:0:0:root:/root:/bin/bash\n")}
	// Every spec that calls tool is a guest role's: a host spec's test that calls it builds its own env.
	e := kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: v, Self: Self, ToolsFile: "mise.guest.toml"}
	us, err := kind.Load(e, specs)
	if err != nil {
		t.Fatalf("rolestest.Units: %v", err)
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
