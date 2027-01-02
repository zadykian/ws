package rex_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
)

// The drop-ins of root's two Rex units, and the file that both take as their source.
const (
	socketDropIn  = "/root/.config/systemd/user/rex.socket.d/ws-fork.conf"
	serviceDropIn = "/root/.config/systemd/user/rex.service.d/ws-fork.conf"
	forkConf      = "files/fork.conf"
)

// Each drop-in is a file of the role's spec, at its unit's path. Its source skips the unit where
// the fork's mark is and sets nothing else, so a moved mark fails here.
func TestForkDropInsHoldTheForksMark(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		File map[string]struct {
			Path        string `toml:"path"`
			Source      string `toml:"source"`
			RequireMark bool   `toml:"require_mark"`
			After       string `toml:"after"`
		} `toml:"file"`
	}
	if err := toml.Unmarshal(text, &spec); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{"rex-fork-socket": socketDropIn, "rex-fork-service": serviceDropIn} {
		f := spec.File[name]
		if f.Path != path || f.Source != forkConf || !f.RequireMark || f.After != "state/rex-server" {
			t.Errorf("file.%s = %+v, want path %s, source %s, require_mark, after the server", name, f, path, forkConf)
		}
	}
	source, err := os.ReadFile(forkConf)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(source), "\n"), "\n")
	if !strings.HasPrefix(lines[0], "# Written by github.com/zadykian/ws") {
		t.Errorf("first line %q, want ws's mark", lines[0])
	}
	var directives []string
	for _, l := range lines[1:] {
		if l != "" && !strings.HasPrefix(l, "#") {
			directives = append(directives, l)
		}
	}
	if want := []string{"[Unit]", "ConditionPathExists=!" + handles.ForkMark}; strings.Join(directives, "\n") != strings.Join(want, "\n") {
		t.Errorf("directives = %q, want %q", directives, want)
	}
}

// The drop-ins are written after the server, root's at 0644, a second plan changes nothing, and a
// file there that ws did not write fails the plan.
func TestForkDropInsFollowTheServer(t *testing.T) {
	t.Parallel()
	m, us := units(t)
	names := kind.Names(us)
	if i, j := slices.Index(names, "state/rex-server"), slices.Index(names, "file/rex-fork-socket"); j < i || slices.Index(names, "file/rex-fork-service") < i {
		t.Errorf("order = %q, want the drop-ins after state/rex-server", names)
	}
	for _, name := range []string{"file/rex-fork-socket", "file/rex-fork-service"} {
		rolestest.Apply(t, rolestest.Unit(t, us, name))
	}
	for _, path := range []string{socketDropIn, serviceDropIn} {
		if got := string(m.Files[path]); !strings.Contains(got, "ConditionPathExists=!/etc/ws/fork\n") {
			t.Errorf("%s = %q, want the condition", path, got)
		}
		if mode, set := m.Modes[path]; set && mode != 0o644 {
			t.Errorf("%s mode %o, want 0644", path, mode)
		}
		if owner, set := m.Owners[path]; set && owner != [2]int{} {
			t.Errorf("%s owner %v, want root's", path, owner)
		}
	}
	for _, name := range []string{"file/rex-fork-socket", "file/rex-fork-service"} {
		if got := rolestest.Changes(t, rolestest.Unit(t, us, name)); len(got) != 0 {
			t.Errorf("second plan of %s = %q, want none", name, got)
		}
	}
	m.Files[socketDropIn] = []byte("[Unit]\nConditionPathExists=!/etc/ws/fork\n")
	if _, err := rolestest.Unit(t, us, "file/rex-fork-socket").Step.Plan(t.Context()); err == nil {
		t.Error("a drop-in without ws's mark planned: want a refusal")
	}
}
