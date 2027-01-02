package tailscale

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/ubuntu/fault"
)

// route is a host's slot, and floor a range of the VPN's, a documentation range.
const (
	route = "10.99.16.0/21"
	floor = "198.51.100.0/24"
)

// checkOf runs Check of the slot's route on a node whose status is status, after a run of up that
// held a key.
func checkOf(t *testing.T, status string) ([]string, bool, error) {
	t.Helper()
	return checkRoutes(t, status, route)
}

// checkRoutes runs Check of routes on a node whose status is status, after a run of up that held a
// key, and returns its lines.
func checkRoutes(t *testing.T, status string, routes ...string) ([]string, bool, error) {
	t.Helper()
	m := effecttest.NewMachine()
	m.Files[Mark] = []byte(markText)
	m.Results[statusCmd] = effecttest.Result{Out: []byte(status)}
	var held []Route
	for _, r := range routes {
		held = append(held, Route{Prefix: r})
	}
	faults, checked, err := Check(t.Context(), m, held)
	return fault.Texts(faults), checked, err
}

// A host that no run of up joined with a key, as CI's, goes unchecked, and runs no client.
func TestCheckPassesWithoutTheMark(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	problems, checked, err := Check(t.Context(), m, []Route{{Prefix: route}})
	if err != nil || checked || problems != nil {
		t.Errorf("Check = %q, %v, %v; want unchecked", problems, checked, err)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "run ") }) {
		t.Errorf("calls %q; want no run of the client", m.Calls)
	}
}

func TestCheckPassesARunningNodeThatServesTheRoute(t *testing.T) {
	t.Parallel()
	problems, checked, err := checkOf(t, `{"BackendState":"Running","Self":{"PrimaryRoutes":["`+route+`"],"ExitNodeOption":true}}`)
	if err != nil || !checked || len(problems) != 0 {
		t.Errorf("Check = %q, %v, %v; want a pass", problems, checked, err)
	}
}

// An advertised route that the admin has not approved is missing from PrimaryRoutes.
func TestCheckFailsARouteThatTheTailnetDoesNotServe(t *testing.T) {
	t.Parallel()
	problems, _, err := checkOf(t, `{"BackendState":"Running","Self":{"PrimaryRoutes":["10.99.24.0/21"],"ExitNodeOption":true}}`)
	want := []string{"the tailnet serves no route " + route + ": approve it in the admin console"}
	if err != nil || !slices.Equal(problems, want) {
		t.Errorf("Check = %q, %v; want %q", problems, err, want)
	}
}

// An exit node that the admin has not approved is no option of the node's, and the check names it
// alone.
func TestCheckFailsAnExitNodeThatTheTailnetDoesNotServe(t *testing.T) {
	t.Parallel()
	problems, _, err := checkOf(t, `{"BackendState":"Running","Self":{"PrimaryRoutes":["`+route+`"],"ExitNodeOption":false}}`)
	want := []string{"the tailnet serves the host as no exit node: approve it in the admin console"}
	if err != nil || !slices.Equal(problems, want) {
		t.Errorf("Check = %q, %v; want %q", problems, err, want)
	}
}

// A floor of the VPN's waits for the console as a slot does, and the check names it alone.
func TestCheckFailsAFloorThatTheTailnetDoesNotServe(t *testing.T) {
	t.Parallel()
	problems, _, err := checkRoutes(t, `{"BackendState":"Running","Self":{"PrimaryRoutes":["`+route+`"],"ExitNodeOption":true}}`, route, floor)
	want := []string{"the tailnet serves no route " + floor + ": approve it in the admin console"}
	if err != nil || !slices.Equal(problems, want) {
		t.Errorf("Check = %q, %v; want %q", problems, err, want)
	}
	problems, _, err = checkRoutes(t, `{"BackendState":"Running","Self":{"PrimaryRoutes":["`+floor+`","`+route+`"],"ExitNodeOption":true}}`, route, floor)
	if err != nil || len(problems) != 0 {
		t.Errorf("Check = %q, %v; want a pass with both served", problems, err)
	}
}

func TestCheckFailsANodeThatIsNotRunning(t *testing.T) {
	t.Parallel()
	problems, _, err := checkOf(t, string(statusJSON("NeedsLogin")))
	if err != nil || len(problems) == 0 || problems[0] != "the node is NeedsLogin, not "+tailnet.Running {
		t.Errorf("Check = %q, %v; want the state first", problems, err)
	}
}

// A client that gives no JSON fails the check, with no byte of its output.
func TestCheckFailsWhereTheStatusIsNoJSON(t *testing.T) {
	t.Parallel()
	_, _, err := checkOf(t, "privkey:made-up-leak")
	if err == nil || strings.Contains(err.Error(), "made-up") {
		t.Errorf("Check error = %v; want one with none of the output", err)
	}
}
