package ghcli_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/internal/ghcli"
)

const statusLine = ghcli.GH + " auth status --hostname github.com --active --json hosts"

// account is auth status's JSON of one account at github.com.
func account(state, errText, scopes string) string {
	return `{"hosts":{"github.com":[{"state":"` + state + `","error":"` + errText + `","active":true,` +
		`"host":"github.com","login":"me","scopes":"` + scopes + `","gitProtocol":"https"}]}}`
}

func TestReadLoginTellsEachState(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		json string
		want ghcli.Login
	}{
		"no login":        {`{"hosts":{}}`, ghcli.Login{}},
		"another host":    {`{"hosts":{"ghe.example":[{"state":"success","scopes":"repo"}]}}`, ghcli.Login{}},
		"a login":         {account("success", "", "gist, read:org, repo"), ghcli.Login{In: true, Scopes: []string{"gist", "read:org", "repo"}}},
		"a refused token": {account("error", "HTTP 401: Bad credentials (https://api.github.com/)", ""), ghcli.Login{}},
		"a dead refresh":  {account("refresh_expired", "refresh token for github.com was rejected", ""), ghcli.Login{}},
	} {
		m := effecttest.NewMachine()
		m.Results[statusLine] = effecttest.Result{Out: []byte(c.json)}
		got, err := ghcli.ReadLogin(t.Context(), m)
		if err != nil || got.In != c.want.In || !slices.Equal(got.Scopes, c.want.Scopes) {
			t.Errorf("%s: ReadLogin = %+v, %v; want %+v", name, got, err, c.want)
		}
	}
}

func TestReadLoginFailsWhereGitHubGivesNoAnswer(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		r    effecttest.Result
		want string
	}{
		"a timeout":   {effecttest.Result{Out: []byte(account("timeout", "context deadline exceeded", ""))}, "GitHub gave timeout"},
		"a 502":       {effecttest.Result{Out: []byte(account("error", "HTTP 502", ""))}, "GitHub gave error: HTTP 502"},
		"gh fails":    {effecttest.Result{Err: effecttest.ExitError(1)}, "gh auth status"},
		"no JSON out": {effecttest.Result{Out: []byte("github.com\n")}, "no JSON"},
	} {
		m := effecttest.NewMachine()
		m.Results[statusLine] = c.r
		if _, err := ghcli.ReadLogin(t.Context(), m); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: ReadLogin error = %v; want %q", name, err, c.want)
		}
	}
}

func TestLacksNamesTheScopesOfWsAlone(t *testing.T) {
	t.Parallel()
	l := ghcli.Login{In: true, Scopes: []string{"repo", "admin:public_key", "write:ssh_signing_key"}}
	if got, want := l.Lacks(), []string{"workflow", "admin:ssh_signing_key"}; !slices.Equal(got, want) {
		t.Errorf("Lacks = %q; want %q", got, want)
	}
	if got := (ghcli.Login{In: true, Scopes: ghcli.Scopes}).Lacks(); len(got) > 0 {
		t.Errorf("Lacks of a whole login = %q; want none", got)
	}
}

func TestTheLoginAndTheRefreshAskForWsScopes(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	login := ghcli.GH + " auth login --hostname github.com --web --git-protocol https --scopes " +
		"workflow,admin:public_key,admin:ssh_signing_key"
	refresh := ghcli.GH + " auth refresh --hostname github.com --scopes workflow,admin:public_key,admin:ssh_signing_key"
	m.Results[login], m.Results[refresh] = effecttest.Result{}, effecttest.Result{}
	if err := ghcli.LogIn(t.Context(), m); err != nil {
		t.Fatal(err)
	}
	if err := ghcli.AddScopes(t.Context(), m); err != nil {
		t.Fatal(err)
	}
	if want := []string{"run " + login, "run " + refresh}; !slices.Equal(m.Calls, want) {
		t.Errorf("calls = %q; want %q, both as the user", m.Calls, want)
	}
}
