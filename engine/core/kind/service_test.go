package kind

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

func TestServiceEnablesAndRuns(t *testing.T) {
	t.Parallel()
	for state, want := range map[string][]string{
		"running":   {"enable a.service", "start a.service"},
		"stopped":   {"enable a.service", "stop a.service"},
		"triggered": {"enable a.service"},
		"":          {"enable a.service"},
	} {
		e, _, u, _ := testEnv()
		u.States = map[string]effect.UnitState{"a.service": {Active: state == "stopped"}}
		units := loadOne(t, e, "[service.a]\nunit = \"a.service\"\nenabled = true\nrun = \""+state+"\"\n", nil)
		if err := run(t, e, units); err != nil {
			t.Fatalf("run %q: %v", state, err)
		}
		if !slices.Equal(u.Calls, want) {
			t.Errorf("run %q: calls = %q, want %q", state, u.Calls, want)
		}
	}
}

// A spec that turns a timer off by a value disables and stops the one that an earlier run started.
func TestServiceDisablesAndStops(t *testing.T) {
	t.Parallel()
	const spec = "[service.a]\nunit = \"a.timer\"\ndisabled = true\nrun = \"stopped\"\n"
	e, _, u, _ := testEnv()
	u.States = map[string]effect.UnitState{"a.timer": {Enabled: true, Active: true}}
	units := loadOne(t, e, spec, nil)
	if err := run(t, e, units); err != nil {
		t.Fatal(err)
	}
	if want := []string{"disable a.timer", "stop a.timer"}; !slices.Equal(u.Calls, want) {
		t.Errorf("calls = %q, want %q", u.Calls, want)
	}
	if got := headlines(t, units[0].Step); got != nil {
		t.Errorf("a second plan = %q, want none", got)
	}
	_, err := Load(e, tree(map[string]string{"r/units.toml.tmpl": spec + "enabled = true\n"}))
	if err == nil || !strings.Contains(err.Error(), "enabled or disabled, and never both") {
		t.Errorf("enabled with disabled: Load = %v, want a refusal", err)
	}
}

func TestServiceFilesGiveOneRestart(t *testing.T) {
	t.Parallel()
	e, m, u, _ := testEnv()
	m.Dirs["/etc"] = 0o755
	m.Files["/etc/a.conf"], m.Files["/etc/b.conf"] = []byte("old"), []byte("old")
	u.States = map[string]effect.UnitState{"a.service": {Enabled: true, Active: true}}
	units := loadOne(t, e, "[service.a]\nunit = \"a.service\"\nenabled = true\nrun = \"running\"\n"+
		"[[service.a.file]]\npath = \"/etc/a.conf\"\nsource = \"a\"\n"+
		"[[service.a.file]]\npath = \"/etc/b.conf\"\ntemplate = \"b.tmpl\"\n",
		map[string]string{"a": "new", "b.tmpl": "{{.User}}"})
	if err := run(t, e, units); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(u.Calls, []string{"restart a.service"}) {
		t.Errorf("calls = %q, want one restart", u.Calls)
	}
	if string(m.Files["/etc/a.conf"]) != "new" || string(m.Files["/etc/b.conf"]) != "u" {
		t.Errorf("files = %q, %q; want both written", m.Files["/etc/a.conf"], m.Files["/etc/b.conf"])
	}
}

func TestServicePartTakesAnOwner(t *testing.T) {
	t.Parallel()
	e, m, _, _ := testEnv()
	withAccount(m)
	units := loadOne(t, e, "[service.a]\nunit = \"a.service\"\n"+
		"[[service.a.file]]\npath = \"/home/u/.a/a.conf\"\nowner = \"u\"\nmode = 0o600\nsource = \"a\"\n", map[string]string{"a": "x"})
	if err := run(t, e, units); err != nil {
		t.Fatal(err)
	}
	if got := m.Owners["/home/u/.a/a.conf"]; got != [2]int{1001, 1001} || m.Modes["/home/u/.a/a.conf"] != 0o600 {
		t.Errorf("owner = %v, mode %o; want u's at 600", got, m.Modes["/home/u/.a/a.conf"])
	}
}

func TestServiceRestartsOnDrift(t *testing.T) {
	t.Parallel()
	const spec = "[service.a]\nunit = \"a.service\"\nrun = \"running\"\nlive = [\"show\"]\nconfigured = [\"load\", \"/etc/a.conf\"]\n" +
		"[[service.a.file]]\npath = \"/etc/a.conf\"\nsource = \"a\"\n"
	for _, c := range []struct {
		live string
		want []string
	}{
		{"same", nil},
		{"other", []string{"restart: what show prints is not what the files load", "note the owed restart of a.service", "restart a.service"}},
	} {
		e, m, u, _ := testEnv()
		m.Dirs["/etc"] = 0o755
		m.Files["/etc/a.conf"] = []byte("x")
		u.States = map[string]effect.UnitState{"a.service": {Active: true}}
		m.Results["load /etc/a.conf"] = effecttest.Result{Out: []byte("same")}
		m.Results["show"] = effecttest.Result{Out: []byte(c.live)}
		units := loadOne(t, e, spec, map[string]string{"a": "x"})
		got := headlines(t, units[0].Step)
		slices.Sort(got)
		slices.Sort(c.want)
		if !slices.Equal(got, c.want) {
			t.Errorf("live %q: plan = %q, want %q", c.live, got, c.want)
		}
		// The drift stays until the restart, which must not wait for it.
		p, err := units[0].Step.Plan(t.Context())
		if err == nil {
			err = units[0].Step.Apply(t.Context(), p)
		}
		if restarted := slices.Contains(u.Calls, "restart a.service"); err != nil || restarted != (c.want != nil) {
			t.Errorf("live %q: apply = %v, calls %q; want a restart %t", c.live, err, u.Calls, c.want != nil)
		}
	}
}

func TestServiceRefusesFieldsNoPlanTakes(t *testing.T) {
	t.Parallel()
	e, _, _, _ := testEnv()
	for spec, want := range map[string]string{
		"unit = \"a\"\n":                                            "type's suffix",
		"unit = \"a.service\"\nrun = \"up\"\n":                      `run "up" is none of`,
		"unit = \"a.service\"\nlive = [\"show\"]\n":                 "live goes with configured",
		"unit = \"a.service\"\n[[service.a.file]]\npath = \"/a\"\n": "file 1: a file takes a template or a source",
		"unit = \"a.service\"\n[[service.a.file]]\npath = \"/a\"\nsource = \"f\"\nservice = \"b.service\"\n": "service.a.file.service",
		"unit = \"a.service\"\n[[service.a.file]]\npath = \"/a\"\nsource = \"f\"\nafter = \"file/b\"\n":      "service.a.file.after",
	} {
		_, err := Load(e, tree(map[string]string{"r/units.toml.tmpl": "[service.a]\n" + spec, "r/f": ""}))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("load of\n%s= %v, want %q", spec, err, want)
		}
	}
}

func TestServiceFilesInOneNewDirectoryMakeItOnce(t *testing.T) {
	t.Parallel()
	e, m, u, _ := testEnv()
	m.Dirs["/etc"] = 0o755
	u.States = map[string]effect.UnitState{"a.service": {Enabled: true, Active: true}}
	units := loadOne(t, e, "[service.a]\nunit = \"a.service\"\nenabled = true\nrun = \"running\"\n"+
		"[[service.a.file]]\npath = \"/etc/a.d/a.conf\"\nsource = \"a\"\n"+
		"[[service.a.file]]\npath = \"/etc/a.d/b.conf\"\nsource = \"b\"\n", map[string]string{"a": "a", "b": "b"})
	if err := run(t, e, units); err != nil {
		t.Fatal(err)
	}
	if string(m.Files["/etc/a.d/a.conf"]) != "a" || string(m.Files["/etc/a.d/b.conf"]) != "b" || m.Dirs["/etc/a.d"] != 0o755 {
		t.Errorf("files = %q, %q, dir %o; want both written in the new directory", m.Files["/etc/a.d/a.conf"], m.Files["/etc/a.d/b.conf"], m.Dirs["/etc/a.d"])
	}
}

// A file that goes waits for the files written after it in the spec: a refused check of one of
// them keeps it.
func TestServiceRemovesAFileAfterThoseItWrites(t *testing.T) {
	t.Parallel()
	e, m, u, _ := testEnv()
	m.Dirs["/etc"] = 0o755
	m.Files["/etc/a.env"], m.Files["/etc/b.conf"] = []byte("A=1\n"), []byte("old")
	m.Results["refuse /etc/b.conf.ws-check"] = effecttest.Result{Err: errors.New("exit 1")}
	u.States = map[string]effect.UnitState{"a.service": {Enabled: true, Active: true}}
	units := loadOne(t, e, "[service.a]\nunit = \"a.service\"\nenabled = true\nrun = \"running\"\n"+
		"[[service.a.file]]\npath = \"/etc/a.env\"\ntemplate = \"a.tmpl\"\nabsent_when_empty = true\n"+
		"[[service.a.file]]\npath = \"/etc/b.conf\"\nsource = \"b\"\ncheck = [\"refuse\", \"{}\"]\n",
		map[string]string{"a.tmpl": "", "b": "new"})
	if err := run(t, e, units); err == nil {
		t.Fatal("a file its check refuses was written")
	}
	if _, ok := m.Files["/etc/a.env"]; !ok || string(m.Files["/etc/b.conf"]) != "old" {
		t.Errorf("a.env there = %v, b.conf = %q; want both as they were", ok, m.Files["/etc/b.conf"])
	}
}

// Without systemd's reload, the restart would still run the unit with the drop-in that went.
func TestServiceReloadsAndRestartsAfterARemovedDropIn(t *testing.T) {
	t.Parallel()
	const dropIn = "/etc/systemd/system/a.service.d/b.conf"
	e, m, u, _ := testEnv()
	m.Dirs["/etc"], m.Dirs["/etc/systemd/system/a.service.d"] = 0o755, 0o755
	m.Files["/etc/a.conf"], m.Files[dropIn] = []byte("a"), []byte("[Service]\n")
	u.States = map[string]effect.UnitState{"a.service": {Enabled: true, Active: true}}
	units := loadOne(t, e, "[service.a]\nunit = \"a.service\"\nenabled = true\nrun = \"running\"\n"+
		"[[service.a.file]]\npath = \""+dropIn+"\"\ntemplate = \"b.tmpl\"\nabsent_when_empty = true\n"+
		"[[service.a.file]]\npath = \"/etc/a.conf\"\nsource = \"a\"\n", map[string]string{"a": "a", "b.tmpl": ""})
	want := []string{"note the owed restart of a.service", "remove " + dropIn, "reload systemd's unit files", "restart a.service"}
	if got := headlines(t, units[0].Step); !slices.Equal(got, want) {
		t.Errorf("plan = %q, want %q", got, want)
	}
	if err := run(t, e, units); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Files[dropIn]; ok || !slices.Equal(u.Calls, []string{"daemon-reload", "restart a.service"}) {
		t.Errorf("drop-in there = %v, calls %q; want it gone, then the reload and the restart", ok, u.Calls)
	}
	if got := headlines(t, units[0].Step); got != nil {
		t.Errorf("a second plan = %q, want none", got)
	}
}
