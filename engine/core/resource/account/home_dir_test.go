package account_test

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

func TestHomeDirRefusesALink(t *testing.T) {
	t.Parallel()
	for _, link := range []string{"/home/ws/.local", "/home/ws/.local/share"} {
		m := effecttest.NewMachine()
		m.Links[link] = "/srv/target"
		d := owner.Dir(m, ".local/share", 0o700)
		if _, err := d.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), link+" is a link to") {
			t.Errorf("link at %s: Plan = %v", link, err)
		}
	}
}

func TestHomeDirMakesItsParentsAndSetsItsMode(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	d := owner.Dir(m, ".local/share", 0o700)
	changes, err := d.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("Plan = %v, %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if m.Dirs["/home/ws/.local"] != 0o755 || m.Dirs[d.Path] != 0o700 || m.Owners[d.Path] != [2]int{1000, 1001} {
		t.Errorf("dirs %v, owners %v", m.Dirs, m.Owners)
	}
	if again, err := d.Plan(t.Context()); err != nil || again != nil {
		t.Errorf("second Plan = %v, %v", again, err)
	}
}

func TestHomeDirFixesAWrongModeAndOwner(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Dirs["/home/ws/.ssh"] = 0o755
	d := owner.Dir(m, ".ssh", 0o700)
	changes, _ := d.Plan(t.Context())
	if len(changes) != 1 || !strings.Contains(changes[0].String(), "set owner 1000:1001 and mode 700") {
		t.Fatalf("Plan = %v", changes)
	}
	if err := changes[0].Apply(t.Context()); err != nil || m.Dirs["/home/ws/.ssh"] != 0o700 {
		t.Errorf("Apply = %v, mode %o", err, m.Dirs["/home/ws/.ssh"])
	}
}
