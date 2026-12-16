package claudecfg

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const acmeSource = "https://git.example.internal/team/plugins.git"

var acme = Marketplace{Name: "acme", Source: acmeSource, Key: "WS_CLAUDE_MARKETPLACES"}

// withAcme is a machine whose claude lists the toolkit and its plugins, and the marketplaces given.
func withAcme(markets string) (*effecttest.Machine, Toolkit) {
	m := effecttest.NewMachine()
	m.Files[toolkitBin] = nil
	m.Results[listMarket] = effecttest.Result{Out: []byte(`[{"name":"zadykian","repo":"zadykian/toolkit"}` + markets + `]`)}
	m.Results[listPlugin] = effecttest.Result{Out: []byte(enabled("lint"))}
	tk := toolkitOn(m)
	tk.Marketplaces = Marketplaces{acme}
	return m, tk
}

// The user's other marketplaces come after the plugins' installs, from the one list of claude's.
// One that claude lists, as from its source at a ref, needs nothing.
func TestToolkitPlansTheOtherMarketplacesLast(t *testing.T) {
	t.Parallel()
	m, tk := withAcme("")
	want := []string{"install and enable the plugin lint@zadykian for the user", "add the plugin marketplace acme from " + acmeSource}
	if got := headlines(t, tk); !slices.Equal(got, want) || len(runs(m)) != 2 {
		t.Errorf("plan %q, calls %q; want %q from two lists", got, runs(m), want)
	}
	for _, listed := range []string{`{"name":"acme","url":"https://git.example.internal/team/plugins"}`,
		`{"name":"acme","url":"` + acmeSource + `","ref":"v1"}`} {
		_, tk := withAcme("," + listed)
		if got := headlines(t, tk); len(got) != 1 {
			t.Errorf("%s: plan %q, want the install alone", listed, got)
		}
	}
}

// A name that claude lists from another source fails the plan, and names the key to change.
func TestMarketplacesRefuseAnotherSource(t *testing.T) {
	t.Parallel()
	_, tk := withAcme(`,{"name":"acme","repo":"o/r","ref":"v1"}`)
	_, err := tk.Plan(t.Context())
	if err == nil || !strings.Contains(err.Error(), "from o/r#v1, not "+acmeSource+": give that source in WS_CLAUDE_MARKETPLACES") {
		t.Errorf("plan: %v; want the other source and the key named", err)
	}
}

// An add fails where the marketplace names itself otherwise, naming the key, and where claude then
// lists it from another source than the add took.
func TestMarketplaceAddChecksItsNameAndSource(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ out, after, fail string }{
		"named":       {"cloning\n{\"marketplace\":\"acme\"}\n", `,{"name":"acme","url":"` + acmeSource + `"}`, ""},
		"other name":  {"{\"marketplace\":\"other\"}\n", "", "names itself other, not acme: give that name in WS_CLAUDE_MARKETPLACES"},
		"listed anew": {"{\"marketplace\":\"acme\"}\n", `,{"name":"acme","path":"/abs/plugins"}`, "from /abs/plugins, not " + acmeSource},
	} {
		m, tk := withAcme("")
		changes, err := tk.Plan(t.Context())
		if err != nil || len(changes) != 2 {
			t.Fatalf("%s: %v %v", name, changes, err)
		}
		m.Results[cliPrefix+"marketplace add --json "+acmeSource] = effecttest.Result{Out: []byte(tc.out)}
		m.Results[listMarket] = effecttest.Result{Out: []byte(`[{"name":"zadykian","repo":"zadykian/toolkit"}` + tc.after + `]`)}
		err = changes[1].Apply(t.Context())
		if (err != nil) != (tc.fail != "") || (err != nil && !strings.Contains(err.Error(), tc.fail)) {
			t.Errorf("%s: error %v, want %q", name, err, tc.fail)
		}
	}
}
