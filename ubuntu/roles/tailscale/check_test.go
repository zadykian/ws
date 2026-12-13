package tailscale

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/tailnet"
)

const route = "10.99.2.0/24"

// checkOf runs Check on a node whose status is status, after a run of up that held a key.
func checkOf(t *testing.T, status string) ([]string, bool, error) {
	t.Helper()
	m := effecttest.NewMachine()
	m.Files[Mark] = []byte(markText)
	m.Results[statusCmd] = effecttest.Result{Out: []byte(status)}
	return Check(t.Context(), m, route)
}

// A host that no run of up joined with a key, as CI's, goes unchecked, and runs no client.
func TestCheckPassesWithoutTheMark(t *testing.T) {
	m := effecttest.NewMachine()
	problems, checked, err := Check(t.Context(), m, route)
	if err != nil || checked || problems != nil {
		t.Errorf("Check = %q, %v, %v; want unchecked", problems, checked, err)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "run ") }) {
		t.Errorf("calls %q; want no run of the client", m.Calls)
	}
}

func TestCheckPassesARunningNodeThatServesTheRoute(t *testing.T) {
	problems, checked, err := checkOf(t, `{"BackendState":"Running","Self":{"PrimaryRoutes":["`+route+`"]}}`)
	if err != nil || !checked || len(problems) != 0 {
		t.Errorf("Check = %q, %v, %v; want a pass", problems, checked, err)
	}
}

// An advertised route that the admin has not approved is missing from PrimaryRoutes.
func TestCheckFailsARouteThatTheTailnetDoesNotServe(t *testing.T) {
	problems, _, err := checkOf(t, `{"BackendState":"Running","Self":{"PrimaryRoutes":["10.99.3.0/24"]}}`)
	want := []string{"the tailnet serves no route " + route + ": approve it in the admin console"}
	if err != nil || !slices.Equal(problems, want) {
		t.Errorf("Check = %q, %v; want %q", problems, err, want)
	}
}

func TestCheckFailsANodeThatIsNotRunning(t *testing.T) {
	problems, _, err := checkOf(t, string(statusJSON("NeedsLogin")))
	if err != nil || len(problems) == 0 || problems[0] != "the node is NeedsLogin, not "+tailnet.Running {
		t.Errorf("Check = %q, %v; want the state first", problems, err)
	}
}

// A client that gives no JSON fails the check, with no byte of its output.
func TestCheckFailsWhereTheStatusIsNoJSON(t *testing.T) {
	_, _, err := checkOf(t, "privkey:made-up-leak")
	if err == nil || strings.Contains(err.Error(), "made-up") {
		t.Errorf("Check error = %v; want one with none of the output", err)
	}
}
