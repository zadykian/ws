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
			`"scopes":"admin:public_key, admin:ssh_signing_key, gist, read:org, repo, workflow"}]}}`, 0},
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

// A run stops at its first failed unit. So the login comes after what it needs, and before
// Tailscale's, whose login a new Mac lacks too.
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
	for _, before := range []string{"state/gh", "file/git-config", "file/git-include", "state/ssh-auth-key", "state/ssh-sign-key"} {
		if at(before) > login {
			t.Errorf("%s runs after state/gh-login; want it before, in %q", before, names)
		}
	}
	for _, key := range []string{"state/gh-auth-key", "state/gh-sign-key"} {
		if at(key) < login || at(key) > at("state/tailscale") {
			t.Errorf("%s runs outside state/gh-login and state/tailscale; want it between, in %q", key, names)
		}
	}
	if at("state/tailscale") < login {
		t.Errorf("state/tailscale runs before state/gh-login; want it after, in %q", names)
	}
}

func TestGitKeyCheckExitsByTheAccountsKeys(t *testing.T) {
	t.Parallel()
	const key = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAKey"
	list := ghcli.GH + " api --paginate user/ssh_signing_keys --jq .[] | [.id, .title, .key] | @tsv"
	for listed, want := range map[string]int{"9\tstudio ws-sign 1A2B3C4D\t" + key + "\n": 0, "": 1} {
		p := withEnv(fakeProcess(), map[string]string{"HOME": "/Users/v"})
		m := p.Machine.(*effecttest.Machine)
		m.Files["/Users/v/.ssh/ws-sign.pub"] = []byte(key + " ws-sign\n")
		m.Results["scutil --get LocalHostName"] = effecttest.Result{Out: []byte("studio\n")}
		m.Results["ioreg -rd1 -c IOPlatformExpertDevice"] = effecttest.Result{
			Out: []byte(`"IOPlatformUUID" = "1A2B3C4D-0000-4000-8000-000000000001"`),
		}
		m.Results[list] = effecttest.Result{Out: []byte(listed)}
		if status, _, stderr := runWs(p, "macos", "git", "sign-key", "--check"); status != want {
			t.Errorf("listed %q: status = %d, stderr = %q; want %d", listed, status, stderr, want)
		}
		if w := slices.DeleteFunc(slices.Clone(m.Calls), func(c string) bool { return !strings.Contains(c, " -X ") }); len(w) > 0 {
			t.Errorf("listed %q: writes = %q; want none from --check", listed, w)
		}
	}
}
