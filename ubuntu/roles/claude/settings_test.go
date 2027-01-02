package claude

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/internal/claudecfg/claudecfgtest"
	"github.com/zadykian/ws/ubuntu/values"
)

// A guest's set, developer, goes into a new file, with the hook that records a fork's sessions.
func TestSettingsPartsAddTheDeveloperSet(t *testing.T) {
	t.Parallel()
	a := account.Account{User: account.User{Name: "root", Home: "/root"}}
	parts := SettingsParts(values.Default(), a, effecttest.NewMachine(), nil, nil)
	var changes []string
	for _, p := range parts {
		got, err := p.Plan(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range got {
			changes = append(changes, c.String())
		}
	}
	want := "create /root/.claude/settings.json with: permissions.allow, permissions.deny, hooks.SessionStart"
	if !slices.Equal(changes, []string{want}) {
		t.Errorf("changes %q, want %q", changes, want)
	}
}

// The marketplaces of the values go in beside the hook, in the one write of the settings.
func TestSettingsPartsAddTheValuesMarketplaces(t *testing.T) {
	t.Parallel()
	v, err := values.Parse([]byte("WS_CLAUDE_MARKETPLACES:\n  acme: {source: github, repo: acme/plugins}\n"))
	if err != nil {
		t.Fatal(err)
	}
	a := account.Account{User: account.User{Name: "root", Home: "/root"}}
	got, err := SettingsParts(v, a, effecttest.NewMachine(), nil, nil)[0].Plan(t.Context())
	if err != nil || len(got) != 1 || !strings.HasSuffix(got[0].String(),
		"hooks.SessionStart, extraKnownMarketplaces.acme.source.source, extraKnownMarketplaces.acme.source.repo") {
		t.Errorf("plan = %v, %v; want one write of the hook and the marketplace", got, err)
	}
}

// mise merges the held keys and the choices into root's settings, and links the rules. Each source
// is a shared file, which it reaches through the guest's conf.d link.
func TestMiseEntriesReachTheSharedFiles(t *testing.T) {
	t.Parallel()
	claudecfgtest.Dotfiles(t, "mise.guest.toml", "../../guest/mise/conf.d/claude")
}
