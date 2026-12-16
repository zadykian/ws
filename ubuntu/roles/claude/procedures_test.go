package claude

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

// The marketplaces of the values come after the toolkit's plugins, and an add that fails names
// their key.
func TestPluginsPartsAddTheValuesMarketplacesLast(t *testing.T) {
	t.Parallel()
	const add = "env -i -C /root HOME=/root PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin " +
		"env -u CLAUDE_CONFIG_DIR /root/.local/bin/claude plugin marketplace add --json acme/plugins"
	var v values.Values
	v.Claude.Marketplaces = []values.Marketplace{{Name: "acme", Source: "acme/plugins"}}
	m := effecttest.NewMachine()
	m.Results[add] = effecttest.Result{Out: []byte(`{"marketplace":"other"}`)}
	parts := PluginsParts(v, rootAccount, m, nil, nil)
	if len(parts) != 1 {
		t.Fatalf("parts = %v, want the toolkit alone", parts)
	}
	changes, err := parts[0].Plan(t.Context())
	if err != nil || len(changes) != 7 {
		t.Fatalf("plan = %v, %v; want the toolkit's six changes, then the add", changes, err)
	}
	last := changes[len(changes)-1]
	if err := last.Apply(t.Context()); last.String() != "add the plugin marketplace acme from acme/plugins" ||
		err == nil || !strings.Contains(err.Error(), "give that name in WS_CLAUDE_MARKETPLACES") {
		t.Errorf("last change %q: %v; want the add, whose error names the key", last, err)
	}
}
