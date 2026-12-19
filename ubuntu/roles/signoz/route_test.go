package signoz_test

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	route       = "/etc/caddy/routes.d/signoz.caddy"
	caddySealed = "/etc/credstore.encrypted/ws-dns-token"
)

// routeUnit loads signoz's spec on a host named host whose Caddy runs, as its token is sealed.
// Stand-ins hold caddy's service and the registry's and incus's units that the chain waits on.
func routeUnit(t *testing.T, host string) (*effecttest.Machine, *effecttest.Units, kind.Unit) {
	t.Helper()
	fsys := rolestest.Specs(t, "signoz/units.toml.tmpl", "signoz/files/signoz.caddy.tmpl",
		"signoz/files/var-lib-ws-signoz-clickhouse.mount", "signoz/files/ws-signoz-trim.service", "signoz/files/ws-signoz-trim.timer")
	fsys["caddy/units.toml.tmpl"] = &fstest.MapFile{Data: []byte("[service.caddy]\nunit = \"caddy.service\"\nrun = \"running\"\n")}
	fsys["registry/units.toml.tmpl"] = &fstest.MapFile{Data: []byte("[service.registry-wipe]\nunit = \"ws-registry-wipe.timer\"\nrun = \"running\"\n")}
	fsys["incus/units.toml.tmpl"] = &fstest.MapFile{Data: []byte("[state.incus-guests]\nafter = \"compose/signoz\"\n\n" +
		"[state.incus-guests.run]\nuser = \"root\"\ncommand = [\"true\"]\ncreates = [\"/etc\"]\n")}
	v, err := values.ParseHost(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	m.Files["/etc/hostname"] = []byte(host + "\n")
	m.Files[caddySealed] = []byte("sealed")
	m.Dirs["/etc"], m.Dirs["/etc/caddy"] = 0o755, 0o755
	u := &effecttest.Units{States: map[string]effect.UnitState{"caddy.service": {Active: true, Enabled: true}}}
	us, err := kind.Load(kind.Env{M: m, U: u, Out: &effecttest.Out{}, Data: v, Self: rolestest.Self}, fsys)
	if err != nil {
		t.Fatal(err)
	}
	return m, u, rolestest.Unit(t, us, "file/signoz-route")
}

// apply applies u's plan.
func apply(t *testing.T, u kind.Unit) {
	t.Helper()
	if err := u.Step.Apply(t.Context(), rolestest.Plan(t, u)); err != nil {
		t.Fatal(err)
	}
}

// The route passes the host's signoz name to the UI on loopback, and its change reloads Caddy. A
// second run changes nothing.
func TestTheRoutePassesSignozsNameToTheUI(t *testing.T) {
	t.Parallel()
	m, units, u := routeUnit(t, "box")
	if got := rolestest.Changes(t, u); len(got) == 0 {
		t.Fatal("first plan is empty, want the route written")
	}
	apply(t, u)
	text := string(m.Files[route])
	if !strings.HasPrefix(text, "# Written by github.com/zadykian/ws") {
		t.Errorf("%s has no header:\n%s", route, text)
	}
	for _, line := range []string{"\n@signoz host signoz.box.zadykian.work\n", "\nhandle @signoz {\n", "\n\treverse_proxy 127.0.0.1:3301\n"} {
		if !strings.Contains(text, line) {
			t.Errorf("%s lacks %q:\n%s", route, line, text)
		}
	}
	if !slices.Contains(units.Calls, "reload caddy.service") || slices.Contains(units.Calls, "restart caddy.service") {
		t.Errorf("calls %q, want caddy.service reloaded alone", units.Calls)
	}
	if got := rolestest.Changes(t, u); got != nil {
		t.Errorf("second plan %q, want none", got)
	}
}

// The route's reload would start a Caddy that is off, so the route waits for the token.
func TestTheRouteWaitsForCaddysToken(t *testing.T) {
	t.Parallel()
	m, units, u := routeUnit(t, "box")
	delete(m.Files, caddySealed)
	units.States["caddy.service"] = effect.UnitState{}
	if got := rolestest.Changes(t, u); got != nil {
		t.Errorf("plan %q with Caddy off, want none", got)
	}
}

// The route reaches the port that the forged compose file publishes the UI on, on loopback.
func TestTheRouteReachesTheUIsPublishedPort(t *testing.T) {
	t.Parallel()
	m, _, u := routeUnit(t, "box")
	apply(t, u)
	up := regexp.MustCompile(`reverse_proxy (127\.0\.0\.1:\d+)\n`).FindStringSubmatch(string(m.Files[route]))
	compose, err := os.ReadFile("deployment/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if up == nil || !strings.Contains(string(compose), "\n    - "+up[1]+":8080\n") {
		t.Errorf("the route's upstream %q is no port that compose.yaml publishes the UI on", up)
	}
}

// SigNoz asks no login, so the route refuses another site's request before it proxies, as a
// guest's page sends from a browser of the tailnet. A link's page load passes.
func TestTheRouteRefusesAnotherSitesRequest(t *testing.T) {
	t.Parallel()
	m, _, u := routeUnit(t, "box")
	apply(t, u)
	text := string(m.Files[route])
	guard := "\t@foreign {\n\t\theader Sec-Fetch-Site *-site\n\t\tnot {\n\t\t\tmethod GET\n" +
		"\t\t\theader Sec-Fetch-Mode navigate\n\t\t\theader Sec-Fetch-Dest document\n\t\t}\n\t}\n" +
		"\trespond @foreign 403\n\treverse_proxy 127.0.0.1:3301\n}\n"
	if !strings.HasSuffix(text, guard) {
		t.Errorf("%s ends with no refusal of another site's request before the proxy:\n%s", route, text)
	}
}

func TestTheRouteRefusesAHostsNameThatIsNoLabel(t *testing.T) {
	t.Parallel()
	m, _, u := routeUnit(t, "Bad_Name")
	if _, err := u.Step.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "no DNS label of lower case") {
		t.Errorf("plan = %v, want the name refused", err)
	}
	if _, ok := m.Files[route]; ok {
		t.Error("the route was written")
	}
}
