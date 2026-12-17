package review_test

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
	"github.com/zadykian/ws/ubuntu/values"
)

// units loads review's spec in a guest whose own values are yml, with a stand-in for gh's login,
// which the cleanup follows.
func units(t *testing.T, yml string) (*effecttest.Machine, kind.Env, kind.Unit) {
	t.Helper()
	v, err := values.Parse([]byte(yml))
	if err != nil {
		t.Fatal(err)
	}
	fsys := rolestest.Specs(t, "review/units.toml.tmpl", "review/files/ws-review-prune.service", "review/files/ws-review-prune.timer")
	fsys["devtools/units.toml.tmpl"] = &fstest.MapFile{Data: []byte("[state.devtools-gh-hosts.run]\nuser = \"root\"\ncommand = [\"true\"]\ncreates = [\"/etc\"]\n")}
	spec := strings.Replace(string(fsys["review/units.toml.tmpl"].Data), `"file/devtools-gh-hosts"`, `"state/devtools-gh-hosts"`, 1)
	fsys["review/units.toml.tmpl"] = &fstest.MapFile{Data: []byte(spec)}
	m := effecttest.NewMachine()
	m.Dirs["/etc/systemd/system"] = 0o755
	e := kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: v, Side: "guest", Self: rolestest.Self}
	us, err := kind.Load(e, fsys)
	if err != nil {
		t.Fatal(err)
	}
	return m, e, rolestest.Unit(t, us, "service/review-prune")
}

// The reviewer guest's timer runs the cleanup every 10 minutes, the first run 10 minutes after
// its start. Its service runs none in a fork, which clones the units. A second run changes
// nothing.
func TestTheReviewerGuestPrunesEveryTenMinutes(t *testing.T) {
	t.Parallel()
	m, e, u := units(t, "WS_REVIEW: {}\n")
	p := rolestest.Plan(t, u)
	if err := u.Step.Apply(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	for path, wants := range map[string][]string{
		"/etc/systemd/system/ws-review-prune.service": {"Type=oneshot\n", "ExecStart=" + rolestest.Self + " ubuntu guest review prune\n",
			"ConditionPathExists=!/etc/ws/fork\n", "Environment=HOME=/root\n"},
		"/etc/systemd/system/ws-review-prune.timer": {"OnActiveSec=10min\n", "OnUnitActiveSec=10min\n", "WantedBy=timers.target\n"},
	} {
		for _, want := range wants {
			if !strings.Contains(string(m.Files[path]), want) {
				t.Errorf("%s lacks %q:\n%s", path, want, m.Files[path])
			}
		}
	}
	calls := strings.Join(e.U.(*effecttest.Units).Calls, "\n")
	for _, want := range []string{"enable ws-review-prune.timer", "start ws-review-prune.timer"} {
		if !strings.Contains(calls, want) {
			t.Errorf("calls %q lack %q", calls, want)
		}
	}
	if got := rolestest.Changes(t, u); got != nil {
		t.Errorf("second plan = %q, want none", got)
	}
}

// Any other guest plans nothing: its forks hold no round.
func TestAnotherGuestHoldsNoCleanup(t *testing.T) {
	t.Parallel()
	for _, yml := range []string{"", "WS_REVIEW:\n"} {
		m, e, u := units(t, yml)
		if got := rolestest.Changes(t, u); got != nil {
			t.Errorf("%q: plan = %q, want none", yml, got)
		}
		if _, ok := m.Files["/etc/systemd/system/ws-review-prune.timer"]; ok {
			t.Errorf("%q: the timer is written", yml)
		}
		out := e.Out.(*effecttest.Out)
		if !slices.ContainsFunc(out.Lines, func(l string) bool { return strings.Contains(l, "off on this machine") }) {
			t.Errorf("%q: out %q, want the unit off", yml, out.Lines)
		}
	}
}

// The host takes no unit of review's: a side loads the roles that hold its mise file alone.
func TestTheCleanupIsNoUnitOfTheHost(t *testing.T) {
	t.Parallel()
	if _, err := os.Stat("mise.host.toml"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat mise.host.toml = %v, want none", err)
	}
}
