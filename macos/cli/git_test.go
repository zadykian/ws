package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/internal/ghcli"
)

const ghStatus = ghcli.GH + " auth status --hostname github.com --active --json hosts"

func TestGitLoginCheckExitsByTheLogin(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, status string
		want         int
	}{
		{"every scope", `{"hosts":{"github.com":[{"state":"success",` +
			`"scopes":"admin:ssh_signing_key, gist, read:org, repo, workflow"}]}}`, 0},
		{"a scope short", `{"hosts":{"github.com":[{"state":"success","scopes":"repo, workflow"}]}}`, 1},
		{"no login", `{"hosts":{}}`, 1},
	} {
		p := fakeProcess()
		m := p.Machine.(*effecttest.Machine)
		m.Results[ghStatus] = effecttest.Result{Out: []byte(tc.status)}
		if status, _, stderr := runWs(p, "macos", "git", "login", "--check"); status != tc.want {
			t.Errorf("%s: status = %d, stderr = %q; want %d", tc.name, status, stderr, tc.want)
		}
		if want := []string{"run " + ghStatus}; !slices.Equal(m.Calls, want) {
			t.Errorf("%s: calls = %q; want the status alone", tc.name, m.Calls)
		}
	}
}

func TestGitLoginRefusesRootAndRunsNothing(t *testing.T) {
	t.Parallel()
	p := fakeProcess()
	p.Euid = 0
	status, _, stderr := runWs(p, "macos", "git", "login")
	if status != 1 || !strings.Contains(stderr, "not root") {
		t.Errorf("status = %d, stderr = %q; want 1 and a refusal of root", status, stderr)
	}
	if calls := p.Machine.(*effecttest.Machine).Calls; len(calls) > 0 {
		t.Errorf("calls = %q; want none", calls)
	}
}

// A run stops at its first failed unit, and the login waits on a person. So it comes after what it
// needs, and after gpg's agent and ssh's file. Tailscale's comes last, as a new Mac lacks that too.
func TestTheLoginRunsBetweenItsNeedsAndTailscale(t *testing.T) {
	t.Parallel()
	names := macSpecNames(t, twoServerFacts())
	at := func(name string) int {
		i := slices.Index(names, name)
		if i < 0 {
			t.Fatalf("the Mac's units %q lack %s", names, name)
		}
		return i
	}
	login := at("state/gh-login")
	for _, before := range []string{"state/gh", "file/git-config", "file/git-include", "state/gpg-agent", "file/ssh-config"} {
		if at(before) > login {
			t.Errorf("%s runs after state/gh-login; want it before, in %q", before, names)
		}
	}
	if key := at("state/gh-sign-key"); key < login || key > at("state/tailscale") {
		t.Errorf("state/gh-sign-key runs outside state/gh-login and state/tailscale; want it between, in %q", names)
	}
	if at("state/tailscale") < login {
		t.Errorf("state/tailscale runs before state/gh-login; want it after, in %q", names)
	}
}

func TestGitSignKeyCheckExitsByTheAccountsKeys(t *testing.T) {
	t.Parallel()
	const key = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAICH5pNfWuuxyJlL78uxP6bArxz974NMiWW7FRsuSz1d3"
	list := ghcli.GH + " api --paginate user/ssh_signing_keys --jq .[] | [.id, .title, .key] | @tsv"
	for listed, want := range map[string]int{"9\tnano\t" + key + "\n": 0, "": 1} {
		p := withEnv(fakeProcess(), map[string]string{"WS_KEYS": "[{name: nano, key: " + key + ", card: true}]"})
		m := p.Machine.(*effecttest.Machine)
		m.Results[list] = effecttest.Result{Out: []byte(listed)}
		status, stdout, stderr := runWs(p, "macos", "git", "sign-key", "--check")
		if status != want {
			t.Errorf("listed %q: status = %d, stdout = %q, stderr = %q; want %d", listed, status, stdout, stderr, want)
		}
		if want := []string{"run " + list}; !slices.Equal(m.Calls, want) {
			t.Errorf("listed %q: calls = %q; want the list alone from --check", listed, m.Calls)
		}
	}
}
