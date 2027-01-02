package zed_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/devtools"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
)

const limitsPath = "/etc/security/limits.d/ws-zed.conf"

// loadUnits loads the role's units on a guest with root's empty home.
func loadUnits(t *testing.T) (*effecttest.Machine, []kind.Unit) {
	m := effecttest.NewMachine()
	m.Dirs["/root"] = 0o750
	us := rolestest.UnitsOn(t, m, kind.Env{},
		rolestest.Specs(t, "zed/units.toml.tmpl", "zed/files/settings.json", "zed/files/limits.conf"))
	if got, want := kind.Names(us), []string{"file/zed-nofile", "file/zed-settings"}; !slices.Equal(got, want) {
		t.Fatalf("units = %v; want %v", got, want)
	}
	return m, us
}

func runUnits(t *testing.T, us []kind.Unit) error {
	_, err := step.Run(t.Context(), kind.Steps(us), &effecttest.Out{}, false)
	return err
}

// The limit names root, as limits.conf(5) says a `*` line does not apply to root.
func TestZedNofileNamesRoot(t *testing.T) {
	t.Parallel()
	m, us := loadUnits(t)
	if err := runUnits(t, us); err != nil {
		t.Fatal(err)
	}
	want := "# Written by github.com/zadykian/ws, whose next run replaces any change made here.\n" +
		"root soft nofile 65536\n"
	if got := string(m.Files[limitsPath]); got != want {
		t.Errorf("limits file %q, want %q", got, want)
	}
	if owner, set := m.Owners[limitsPath]; set && owner != [2]int{} {
		t.Errorf("owner %v, want root's", owner)
	}
}

func TestZedSettingsOnAnEmptyHome(t *testing.T) {
	t.Parallel()
	m, us := loadUnits(t)
	if err := runUnits(t, us); err != nil {
		t.Fatal(err)
	}
	if p := "/root/.config/zed/settings.json"; m.Owners[p] != [2]int{} {
		t.Errorf("%s owner %v", p, m.Owners[p])
	}
	for _, dir := range []string{"/root/.config", "/root/.config/zed"} {
		if m.Owners[dir] != [2]int{} {
			t.Errorf("%s owner %v", dir, m.Owners[dir])
		}
	}
	if err := runUnits(t, us); err != nil {
		t.Fatal(err)
	}
	for _, u := range us {
		if got := rolestest.Changes(t, u); len(got) != 0 {
			t.Errorf("%s: second plan = %q, want none", u.Name, got)
		}
	}
}

// The servers sit under root's home.
func TestZedSettingsNameTheToolPathsUnderRootsHome(t *testing.T) {
	t.Parallel()
	m, us := loadUnits(t)
	if err := runUnits(t, us); err != nil {
		t.Fatal(err)
	}
	got := string(m.Files["/root/.config/zed/settings.json"])
	for _, want := range []string{devtools.GoplsPath, devtools.Roslyn("/root"), devtools.DlvPath, devtools.NodePath, devtools.NpmPath} {
		if !strings.Contains(got, `"`+want+`"`) {
			t.Errorf("settings lack %q", want)
		}
	}
}

func TestZedUnitsRefuseALink(t *testing.T) {
	t.Parallel()
	m, us := loadUnits(t)
	m.Links["/root/.config/zed"] = "/srv/target"
	if err := runUnits(t, us); err == nil || !strings.Contains(err.Error(), "/root/.config/zed is a link to /srv/target") {
		t.Errorf("run = %v, want the link at the settings' directory refused", err)
	}
	if _, ok := m.Files["/root/.config/zed/settings.json"]; ok {
		t.Error("settings written through the link")
	}
}
