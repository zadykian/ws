package kind

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// copySpec is a unit that copies the file at from to /usr/local/bin/x.
func copySpec(from string) string {
	return "[file.x]\npath = \"/usr/local/bin/x\"\nmode = 0o755\ncopy = \"" + from + "\"\n"
}

// dryRun plans the first unit and returns each change as a dry run prints it, with any diff.
func dryRun(t *testing.T, units []Unit) []string {
	p, err := units[0].Step.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, c := range p.Changes {
		all = append(all, c.String())
	}
	return all
}

func TestFileCopyWritesItsSource(t *testing.T) {
	t.Parallel()
	root := effect.Attrs{Mode: 0o755}
	for name, live := range map[string]func(m *effecttest.Machine){
		"no file": func(*effecttest.Machine) {},
		"other bytes": func(m *effecttest.Machine) {
			m.Files["/usr/local/bin/x"], m.Root["/usr/local/bin/x"] = []byte("old\n"), root
		},
		"a wrong mode": func(m *effecttest.Machine) {
			m.Files["/usr/local/bin/x"], m.Modes["/usr/local/bin/x"] = []byte("\x00new\n"), 0o644
		},
		"a wrong owner": func(m *effecttest.Machine) {
			m.Files["/usr/local/bin/x"], m.Root["/usr/local/bin/x"] = []byte("\x00new\n"), effect.Attrs{UID: 501, GID: 20, Mode: 0o755}
		},
	} {
		e, m, _, _ := testEnv()
		withBin(m)
		m.Files["/opt/x"] = []byte("\x00new\n")
		live(m)
		units := loadOne(t, e, copySpec("/opt/x"), nil)
		if got := dryRun(t, units); !slices.Equal(got, []string{"write /usr/local/bin/x from /opt/x"}) {
			t.Errorf("%s: plan = %q, want the write with its source and no diff", name, got)
		}
		if !slices.Contains(m.Calls, "read /opt/x") || slices.Contains(m.Calls, "read root /opt/x") {
			t.Errorf("%s: calls = %q, want the source read as the user", name, m.Calls)
		}
		if err := run(t, e, units); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := string(m.Files["/usr/local/bin/x"]); got != "\x00new\n" {
			t.Errorf("%s: content = %q, want the source's", name, got)
		}
		if got, err := m.RootAttrs("/usr/local/bin/x"); err != nil || got != root {
			t.Errorf("%s: attributes = %+v, %v; want root's at 755", name, got, err)
		}
		if got := dryRun(t, units); got != nil {
			t.Errorf("%s: second plan = %q, want none", name, got)
		}
	}
}

// A fresh Mac has none of mise's tools as it plans, so a copy with no source must not fail the load
// or the plan. Its apply fails, and names the unit.
func TestFileCopyWithNoSourceIsDueAndFailsItsApply(t *testing.T) {
	t.Parallel()
	for from, want := range map[string]string{
		"":       "write /usr/local/bin/x from a source that is not there yet",
		"/opt/x": "write /usr/local/bin/x from /opt/x",
	} {
		e, m, _, _ := testEnv()
		withBin(m)
		m.Files["/usr/local/bin/x"], m.Modes["/usr/local/bin/x"] = []byte("old\n"), 0o755
		units := loadOne(t, e, copySpec(from), nil)
		if got := dryRun(t, units); !slices.Equal(got, []string{want}) {
			t.Errorf("%q: plan = %q, want %q", from, got, want)
		}
		err := run(t, e, units)
		if err == nil || !strings.Contains(err.Error(), "file/x: ") || !strings.Contains(err.Error(), want+": nothing is at the source: run what installs it first") {
			t.Errorf("%q: apply = %v, want it to name the unit and the source", from, err)
		}
		if got := string(m.Files["/usr/local/bin/x"]); got != "old\n" {
			t.Errorf("%q: content = %q, want the old file left", from, got)
		}
	}
}

func TestFileCopyTakesNoOtherField(t *testing.T) {
	t.Parallel()
	e, _, _, _ := testEnv()
	for spec, want := range map[string]string{
		copySpec("/opt/x") + "source = \"f\"\n":          "a copy takes path, owner, mode, after and when alone",
		copySpec("") + "source = \"f\"\n":                "a copy takes path, owner, mode, after and when alone",
		copySpec("/opt/x") + "service = \"x.service\"\n": "a copy takes no service",
		copySpec("opt/x"):                                "is not an absolute path",
	} {
		_, err := Load(e, tree(map[string]string{"r/units.toml.tmpl": spec, "r/f": ""}))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("load of %q = %v, want %q", spec, err, want)
		}
	}
}
