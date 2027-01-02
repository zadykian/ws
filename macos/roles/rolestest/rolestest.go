// Package rolestest holds what the unit tests of the Mac's roles share: their specs, loaded on a
// fake Mac, and a unit's plan. The machine and the facts are the test's own, so that a fact which a
// spec reads stands in its test. A failure names the call that made it, as no test function hides
// a frame.
package rolestest

import (
	"io/fs"
	"os"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/macos/facts"
)

// Self is the path of ws that a unit's command names.
const Self = "/ws"

// Specs reads the roles' files of the names, each ROLE/PATH, from a test in a role's directory. A
// test adds a stand-in for a spec whose units its own wait on, or for a file of pins.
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

// Units loads specs, in their order, with the facts f on m, which it gives the account of f's user.
// The units print to the lines that it returns. The test gives m the directories and the files.
func Units(t testing.TB, m *effecttest.Machine, f facts.Mac, specs fs.FS) ([]kind.Unit, *effecttest.Out) {
	return load(t, "rolestest.Units", m, m, f, specs)
}

// UnitsBy loads specs as Units does, for units that act by a machine of the test's own over m.
func UnitsBy(t testing.TB, m *effecttest.Machine, by effect.Machine, f facts.Mac, specs fs.FS) ([]kind.Unit, *effecttest.Out) {
	return load(t, "rolestest.UnitsBy", m, by, f, specs)
}

// load loads specs for units that act by by, a machine over m. A failure names call.
func load(t testing.TB, call string, m *effecttest.Machine, by effect.Machine, f facts.Mac, specs fs.FS) ([]kind.Unit, *effecttest.Out) {
	m.Results["id -u "+f.User] = effecttest.Result{Out: []byte("501\n")}
	m.Results["id -g "+f.User] = effecttest.Result{Out: []byte("20\n")}
	m.Results["dscl . -read /Users/"+f.User+" NFSHomeDirectory"] = effecttest.Result{
		Out: []byte("NFSHomeDirectory: " + f.Home + "\n")}
	out := &effecttest.Out{}
	us, err := kind.Load(kind.Env{M: by, Out: out, Data: f, System: kind.MacOS, Self: Self, User: f.User,
		ToolsFiles: []string{"mise.toml", "mise.macos.toml"}}, specs)
	if err != nil {
		t.Fatalf("%s: %v", call, err)
	}
	return us, out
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
