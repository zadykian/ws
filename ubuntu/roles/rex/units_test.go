package rex_test

import (
	"os"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/values"
)

// units loads the role's spec on a machine with root's account.
func units(t *testing.T) []kind.Unit {
	text, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	v, err := values.Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	m.Results["getent passwd root"] = effecttest.Result{Out: []byte("root:x:0:0:root:/root:/bin/bash\n")}
	e := kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: v, Self: "/usr/local/bin/ws"}
	us, err := kind.Load(e, fstest.MapFS{"rex/units.toml.tmpl": &fstest.MapFile{Data: text}})
	if err != nil {
		t.Fatal(err)
	}
	return us
}

// changes returns the headlines of the plan of the unit of the name.
func changes(t *testing.T, us []kind.Unit, name string) []string {
	i := slices.IndexFunc(us, func(u kind.Unit) bool { return u.Name == name })
	if i < 0 {
		t.Fatalf("no unit %s in %q", name, kind.Names(us))
	}
	p, err := us[i].Step.Plan(t.Context())
	if err != nil {
		t.Fatalf("plan %s: %v", name, err)
	}
	var got []string
	for _, c := range p.Changes {
		got = append(got, step.Headline(c))
	}
	return got
}

// Root's systemd starts at boot and runs now, as Rex's socket is its unit.
func TestRootLingers(t *testing.T) {
	us := units(t)
	if got := changes(t, us, "state/rex-linger"); !slices.Equal(got, []string{"enable lingering for root", "start user@0.service"}) {
		t.Errorf("linger plan = %q", got)
	}
}
