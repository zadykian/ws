package ghcli

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
)

// Host is the GitHub of ws's login.
const Host = "github.com"

// Login is gh's login at Host: none where In is unset, else the scopes that its token holds.
type Login struct {
	In     bool
	Scopes []string
}

// Lacks returns the scopes of Scopes that the login lacks.
func (l Login) Lacks() []string {
	return slices.DeleteFunc(slices.Clone(Scopes), func(s string) bool { return slices.Contains(l.Scopes, s) })
}

// status is what auth status --json prints: each host's accounts, the token left out.
type status struct {
	Hosts map[string][]struct {
		State, Error, Scopes string
	}
}

// ReadLogin reads gh's login at Host by auth status, whose JSON never holds the token. A token
// that GitHub refuses, or whose refresh it refused, is no login, as a new one replaces it. It
// fails where GitHub gives gh no answer, as no login can be told from none then.
func ReadLogin(ctx context.Context, m effect.Machine) (Login, error) {
	out, err := run(ctx, m, "auth", "status", "--hostname", Host, "--active", "--json", "hosts")
	if err != nil {
		return Login{}, fmt.Errorf("gh auth status: %w", err)
	}
	var s status
	if err := json.Unmarshal(out, &s); err != nil {
		return Login{}, fmt.Errorf("gh auth status gave no JSON of the hosts: %w", err)
	}
	accounts := s.Hosts[Host]
	if len(accounts) == 0 {
		return Login{}, nil
	}
	switch a := accounts[0]; {
	case a.State == "success":
		var scopes []string
		for scope := range strings.SplitSeq(a.Scopes, ",") {
			if scope = strings.TrimSpace(scope); scope != "" {
				scopes = append(scopes, scope)
			}
		}
		return Login{In: true, Scopes: scopes}, nil
	case a.State == "refresh_expired" || strings.Contains(a.Error, "HTTP 401"):
		return Login{}, nil
	default:
		return Login{}, fmt.Errorf("gh cannot read its login from %s, as GitHub gave %s: %s", Host, a.State, a.Error)
	}
}

// LogIn logs gh in at Host with Scopes, in the browser. gh prints its one-time code and waits on
// the person at the terminal, so no deadline bounds it.
func LogIn(ctx context.Context, m effect.Machine) error {
	return m.Pass(ctx, false, GH, "auth", "login", "--hostname", Host, "--web", "--git-protocol", "https",
		"--scopes", strings.Join(Scopes, ","))
}

// AddScopes gives gh's login at Host the scopes of Scopes, in the browser, as LogIn does. gh keeps
// the scopes that the login holds.
func AddScopes(ctx context.Context, m effect.Machine) error {
	return m.Pass(ctx, false, GH, "auth", "refresh", "--hostname", Host, "--scopes", strings.Join(Scopes, ","))
}
