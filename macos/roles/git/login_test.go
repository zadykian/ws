package git_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/macos/internal/ghcli"
	"github.com/zadykian/ws/macos/roles/git"
)

const (
	statusLine = ghcli.GH + " auth status --hostname github.com --active --json hosts"
	loginLine  = ghcli.GH + " auth login --hostname github.com --web --git-protocol https --scopes " +
		"workflow,admin:public_key,admin:ssh_signing_key"
	refreshLine = ghcli.GH + " auth refresh --hostname github.com --scopes workflow,admin:public_key,admin:ssh_signing_key"
)

// loggedIn is auth status's JSON of a login at github.com whose token holds scopes.
func loggedIn(scopes string) []byte {
	return []byte(`{"hosts":{"github.com":[{"state":"success","active":true,"scopes":"` + scopes + `"}]}}`)
}

// loginMac is a Mac whose gh reads status as its login, and whose login and refresh pass.
func loginMac(status []byte) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results[statusLine] = effecttest.Result{Out: status}
	m.Results[loginLine], m.Results[refreshLine] = effecttest.Result{}, effecttest.Result{}
	return m
}

func planLogin(t *testing.T, m *effecttest.Machine, terminal bool) []string {
	t.Helper()
	changes, err := git.Login{M: m, Terminal: terminal}.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, c := range changes {
		lines = append(lines, step.Headline(c))
		if err := c.Apply(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	return lines
}

func TestLoginLogsInWhereGhHoldsNone(t *testing.T) {
	t.Parallel()
	for name, status := range map[string]string{
		"no login":          `{"hosts":{}}`,
		"a 401 from GitHub": `{"hosts":{"github.com":[{"state":"error","error":"HTTP 401: refused"}]}}`,
	} {
		m := loginMac([]byte(status))
		lines := planLogin(t, m, true)
		if len(lines) != 1 || !strings.Contains(lines[0], "log gh in to github.com in the browser") {
			t.Errorf("%s: changes = %q; want the login", name, lines)
		}
		if !slices.Contains(m.Calls, "run "+loginLine) {
			t.Errorf("%s: calls = %q; want the login, as the user", name, m.Calls)
		}
	}
}

func TestLoginAddsTheScopesItLacks(t *testing.T) {
	t.Parallel()
	m := loginMac(loggedIn("gist, read:org, repo, workflow"))
	lines := planLogin(t, m, true)
	if want := []string{"would give gh's login the scopes admin:public_key, admin:ssh_signing_key, in the browser"}; !slices.Equal(lines, want) {
		t.Errorf("changes = %q; want %q", lines, want)
	}
	if !slices.Contains(m.Calls, "run "+refreshLine) || slices.Contains(m.Calls, "run "+loginLine) {
		t.Errorf("calls = %q; want the refresh alone", m.Calls)
	}
}

func TestLoginWithEveryScopeChangesNothing(t *testing.T) {
	t.Parallel()
	m := loginMac(loggedIn("admin:public_key, admin:ssh_signing_key, gist, read:org, repo, workflow"))
	if lines := planLogin(t, m, false); len(lines) > 0 {
		t.Errorf("changes = %q; want none", lines)
	}
}

// With no terminal, gh would wait on nobody until its code expires: the run fails at once.
func TestLoginWithNoTerminalFailsAndRunsNoGh(t *testing.T) {
	t.Parallel()
	for _, status := range [][]byte{[]byte(`{"hosts":{}}`), loggedIn("repo")} {
		m := loginMac(status)
		changes, err := git.Login{M: m}.Plan(t.Context())
		if err != nil || len(changes) != 1 {
			t.Fatalf("plan = %v, %v; want one change", changes, err)
		}
		if err := changes[0].Apply(t.Context()); err == nil || !strings.Contains(err.Error(), "run ws macos setup in a terminal") {
			t.Errorf("apply with no terminal = %v; want one that names the run", err)
		}
		if len(m.Calls) != 1 {
			t.Errorf("calls = %q; want the status alone", m.Calls)
		}
	}
}

func TestAFailedLoginNamesTheNextRun(t *testing.T) {
	t.Parallel()
	m := loginMac([]byte(`{"hosts":{}}`))
	m.Results[loginLine] = effecttest.Result{Err: errors.New("exit status 1")}
	changes, err := git.Login{M: m, Terminal: true}.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("plan = %v, %v; want one change", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err == nil || !strings.Contains(err.Error(), "run ws macos setup again to log in") {
		t.Errorf("a failed login = %v; want one that names the next run", err)
	}
}

func TestLoginFailsWhereGitHubGivesNoAnswer(t *testing.T) {
	t.Parallel()
	m := loginMac([]byte(`{"hosts":{"github.com":[{"state":"timeout","error":"context deadline exceeded"}]}}`))
	_, err := git.Login{M: m, Terminal: true}.Plan(t.Context())
	if err == nil || !strings.Contains(err.Error(), "GitHub gave timeout") || !strings.Contains(err.Error(), "once GitHub answers") {
		t.Errorf("plan = %v; want a failure that says GitHub gave no answer", err)
	}
}
