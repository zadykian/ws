package claude_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/claude"
)

// inHome is how the Mac runs claude: in the user's home, as a project's settings would count where
// it runs, and with no CLAUDE_CONFIG_DIR.
const inHome = `sh -c cd "$1" && shift && exec "$@" sh /Users/v env -u CLAUDE_CONFIG_DIR /opt/homebrew/bin/claude plugin `

// Without claude, which the apps' run installs after ws's units, the unit has nothing to do and
// runs nothing. The apps' run sets the plugins up.
func TestPluginsWaitForClaude(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	changes, err := claude.Plugins(m, "/Users/v").Plan(t.Context())
	if err != nil || len(changes) > 0 {
		t.Errorf("plan = %v, %v; want none", changes, err)
	}
	for _, c := range m.Calls {
		if strings.HasPrefix(c, "run ") {
			t.Errorf("ran %q", c)
		}
	}
}

// With claude, the toolkit's plugins go in as a guest's do, by the user's claude in the home.
func TestPluginsInstallTheToolkitInTheHome(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[claude.Bin] = nil
	m.Results[inHome+"marketplace list --json"] = effecttest.Result{Out: []byte(`[{"name":"zadykian","repo":"zadykian/toolkit"}]`)}
	m.Results[inHome+"list --json"] = effecttest.Result{Out: []byte(`[{"id":"flow@zadykian","scope":"user","enabled":true}]`)}
	changes, err := claude.Plugins(m, "/Users/v").Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range changes {
		got = append(got, c.String())
	}
	want := []string{"install and enable the plugin design@zadykian for the user", "install and enable the plugin docs@zadykian for the user",
		"install and enable the plugin lean@zadykian for the user", "install and enable the plugin lint@zadykian for the user"}
	if !slices.Equal(got, want) {
		t.Errorf("plan = %q, want %q", got, want)
	}
	m.Results[inHome+"install --json --scope user design@zadykian"] = effecttest.Result{}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Error(err)
	}
}
