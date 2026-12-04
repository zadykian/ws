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

const systemPath = "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// asRoot is the line by which a run state calls a command as root, without the caller's session.
const asRoot = "env HOME=/root env -u XDG_RUNTIME_DIR -u DBUS_SESSION_BUS_ADDRESS " + systemPath + " "

// The server's unit and its check, as the machine sees them.
const (
	install = asRoot + "env XDG_RUNTIME_DIR=/run/user/0 rex server install"
	enabled = asRoot + "systemctl --user -M root@ is-enabled rex.socket"
)

// claudesLast stands for claude's unit that the skill waits on, as claude's spec waits on others.
const claudesLast = "[state.claude-marketplaces]\nrun = { user = \"root\", command = [\"true\"], check = [\"true\"] }\n"

// units loads the role's spec on a machine with root's account.
func units(t *testing.T) (*effecttest.Machine, []kind.Unit) {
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
	us, err := kind.Load(e, fstest.MapFS{"rex/units.toml.tmpl": &fstest.MapFile{Data: text},
		"claude/units.toml.tmpl": &fstest.MapFile{Data: []byte(claudesLast)}})
	if err != nil {
		t.Fatal(err)
	}
	return m, us
}

// plan plans the unit of the name.
func plan(t *testing.T, us []kind.Unit, name string) (kind.Unit, step.Plan) {
	i := slices.IndexFunc(us, func(u kind.Unit) bool { return u.Name == name })
	if i < 0 {
		t.Fatalf("no unit %s in %q", name, kind.Names(us))
	}
	p, err := us[i].Step.Plan(t.Context())
	if err != nil {
		t.Fatalf("plan %s: %v", name, err)
	}
	return us[i], p
}

// changes returns the headlines of the plan of the unit of the name.
func changes(t *testing.T, us []kind.Unit, name string) []string {
	_, p := plan(t, us, name)
	var got []string
	for _, c := range p.Changes {
		got = append(got, step.Headline(c))
	}
	return got
}

// rex server install reaches root's systemd, which lingering starts, so lingering comes first. The
// skill follows claude's last write of its settings.
func TestRootLingersBeforeItsServerInstalls(t *testing.T) {
	_, us := units(t)
	want := []string{"state/claude-marketplaces", "state/rex-skill", "state/rex-linger", "state/rex-server"}
	if got := kind.Names(us); !slices.Equal(got, want) {
		t.Errorf("order = %q, want %q", got, want)
	}
	if got := changes(t, us, "state/rex-linger"); !slices.Equal(got, []string{"enable lingering for root", "start user@0.service"}) {
		t.Errorf("linger plan = %q", got)
	}
}

// The server installs where root's systemd says other than enabled of its socket, or cannot be
// reached, and not where the socket is enabled.
func TestRootsServerInstallsUnlessItsSocketIsEnabled(t *testing.T) {
	for _, tc := range []struct {
		name  string
		check effecttest.Result
		runs  bool
	}{
		{"enabled", effecttest.Result{Out: []byte("enabled\n")}, false},
		{"disabled", effecttest.Result{Out: []byte("disabled\n"), Err: os.ErrInvalid}, true},
		{"linked", effecttest.Result{Out: []byte("linked\n")}, true},
		{"no manager", effecttest.Result{Err: os.ErrInvalid}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, us := units(t)
			m.Results[enabled] = tc.check
			m.Results[install] = effecttest.Result{}
			got := changes(t, us, "state/rex-server")
			if want := []string{"run env XDG_RUNTIME_DIR=/run/user/0 rex server install as root"}; tc.runs != slices.Equal(got, want) {
				t.Errorf("plan = %q, want the install %v", got, tc.runs)
			}
			u, p := plan(t, us, "state/rex-server")
			if err := u.Step.Apply(t.Context(), p); err != nil {
				t.Fatal(err)
			}
			if slices.Contains(m.Calls, "run "+install) != tc.runs {
				t.Errorf("calls %q, want the install %v", m.Calls, tc.runs)
			}
		})
	}
}

// The skill's unit runs ws's command where its check, the same command with --check, fails.
func TestTheSkillRunsWhereItsCheckFails(t *testing.T) {
	const skill = asRoot + "/usr/local/bin/ws ubuntu guest rex skill"
	for _, tc := range []struct {
		name  string
		check effecttest.Result
		runs  bool
	}{
		{"done", effecttest.Result{}, false},
		{"due", effecttest.Result{Err: os.ErrInvalid}, true},
	} {
		m, us := units(t)
		m.Results[skill+" --check"] = tc.check
		m.Results[skill] = effecttest.Result{}
		u, p := plan(t, us, "state/rex-skill")
		if err := u.Step.Apply(t.Context(), p); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(m.Calls, "run "+skill) != tc.runs {
			t.Errorf("%s: calls %q, want the skill %v", tc.name, m.Calls, tc.runs)
		}
	}
}
