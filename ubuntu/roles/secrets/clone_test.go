package secrets_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
)

// cloneRun is the line that removes a guest's clone of old, in ws's env for root.
const cloneRun = "env HOME=/root env -u XDG_RUNTIME_DIR -u DBUS_SESSION_BUS_ADDRESS " +
	"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin "

// guestUnits loads the role's spec on a guest, with its files.
func guestUnits(t *testing.T) (*effecttest.Machine, []kind.Unit) {
	fsys := fstest.MapFS{}
	for _, name := range []string{"units.toml.tmpl", "files/run-ws-secretskey.mount", "files/ws-secrets-fetch.service", "files/ws-secrets-fetch.timer"} {
		text, err := os.ReadFile(name) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		fsys[filepath.Join("secrets", name)] = &fstest.MapFile{Data: text}
	}
	m := effecttest.NewMachine()
	m.Results["getent passwd root"] = effecttest.Result{Out: []byte("root:x:0:0:root:/root:/bin/bash\n")}
	e := kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Side: "guest", Self: "/usr/local/bin/ws"}
	units, err := kind.Load(e, fsys)
	if err != nil {
		t.Fatal(err)
	}
	return m, units
}

// A guest's one unit removes its clone of old, and plans nothing where none stands. The host keeps
// its clone, as its mise.host.toml lacks the unit (TestSpecsMatchMiseLines).
func TestAGuestRemovesItsCloneOfOld(t *testing.T) {
	t.Parallel()
	m, units := guestUnits(t)
	if got := kind.Names(units); !slices.Equal(got, []string{"state/secrets-clone-gone"}) {
		t.Fatalf("the guest's units are %q, want the clone's removal alone", got)
	}
	check, remove := cloneRun+"test ! -e /var/lib/ws/secrets", cloneRun+"rm -rf -- /var/lib/ws/secrets"
	m.Results[check] = effecttest.Result{Err: errors.New("exit status 1")}
	m.Results[remove] = effecttest.Result{}
	p, err := units[0].Step.Plan(t.Context())
	if err != nil || len(p.Changes) != 1 {
		t.Fatalf("plan with a clone = %v, %v; want one change", p.Changes, err)
	}
	if err := units[0].Step.Apply(t.Context(), p); err != nil || !slices.Contains(m.Calls, "run "+remove) {
		t.Fatalf("apply = %v; calls %q, want %q", err, m.Calls, remove)
	}
	m.Results[check] = effecttest.Result{}
	if p, err := units[0].Step.Plan(t.Context()); err != nil || len(p.Changes) != 0 {
		t.Errorf("plan without a clone = %v, %v; want none", p.Changes, err)
	}
}
