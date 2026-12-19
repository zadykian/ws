package cli

import (
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

// caddyUnits are the caddy role's units, a host's alone, in their order.
var caddyUnits = []string{"deb/caddy", "state/caddy-build", "credential/ws-dns-token", "service/caddy", "state/caddy-ufw", "service/caddy-ports"}

const (
	caddyfile   = "/etc/caddy/Caddyfile"
	caddyDropIn = "/etc/systemd/system/caddy.service.d/ws.conf"
	caddySealed = "/etc/credstore.encrypted/ws-dns-token"
	caddyRuns   = "sh -c readlink /proc/$(systemctl show -P MainPID caddy.service)/exe; " +
		"[ /run/credentials/caddy.service/ws-dns-token -nt " + caddySealed + " ] && echo token || echo old token"
	caddyLoads = "sh -c readlink -f /usr/bin/caddy && echo token"
)

// caddyMachine is a host of slot 9, whose bridge is at 10.99.9.1, named name. Its token is
// sealed, and its caddy takes the new Caddyfile and runs the binary in place with that token.
func caddyMachine(name string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Files["/etc/hostname"] = []byte(name + "\n")
	for _, d := range []string{"/etc", "/etc/systemd", "/etc/systemd/system", "/etc/caddy"} {
		m.Dirs[d] = 0o755
	}
	m.Files[caddySealed] = []byte("sealed")
	m.Results["/usr/bin/caddy adapt --config "+caddyfile+".ws-check --adapter caddyfile"] = effecttest.Result{}
	for _, line := range []string{caddyRuns, caddyLoads} {
		m.Results[line] = effecttest.Result{Out: []byte("/usr/bin/caddy\ntoken\n")}
	}
	return m
}

// Caddy ends TLS on the host: a guest runs none.
func TestCaddyRunsOnTheHostAlone(t *testing.T) {
	t.Parallel()
	for side, v := range sideValues(t) {
		names := specLines(t, side, v)
		for _, name := range caddyUnits {
			if slices.Contains(names, name) != (side == "host") {
				t.Errorf("the %s's specs: %s is there %v", side, name, slices.Contains(names, name))
			}
		}
	}
	if _, err := os.Stat(rolesDir + "/caddy/mise.guest.toml"); err == nil {
		t.Error("the role holds a mise.guest.toml: a guest runs no Caddy")
	}
}

// The run that seals the token starts Caddy with it.
func TestCaddyUnitsRunInTheirOrder(t *testing.T) {
	t.Parallel()
	for i := 1; i < len(caddyUnits); i++ {
		before(t, caddyUnits[i-1], caddyUnits[i])
	}
}

// The build's check fails on a new host, so its run is due: ws's own command, as root.
func TestCaddyIsBuiltByWssCommand(t *testing.T) {
	t.Parallel()
	got, err := planned(t, hostSpecs(t, effecttest.NewMachine()), "state/caddy-build")
	if want := []string{"run /usr/local/bin/ws ubuntu host caddy build as root"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("plan = %q, %v, want %q", got, err, want)
	}
}

func TestCaddyLetsHTTPSInFromTheTailnetAlone(t *testing.T) {
	t.Parallel()
	got, err := planned(t, hostSpecs(t, effecttest.NewMachine()), "state/caddy-ufw")
	want := []string{"ufw allow in on tailscale0 from any to any port 444 proto tcp"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("plan = %q, %v, want %q", got, err, want)
	}
}

func TestCaddyServesTheHostsZone(t *testing.T) {
	t.Parallel()
	m := caddyMachine("runner-1")
	units := slotUnits(t, m)
	if got := applyUnit(t, units, "service/caddy"); len(got) == 0 {
		t.Fatal("first plan is empty, want the files written and Caddy started")
	}
	text := string(m.Files[caddyfile])
	for _, line := range []string{
		"\n\tadmin unix//run/caddy/admin.sock|0600\n",
		"\tauto_https disable_redirects\n", "\thttps_port 444\n",
		"\tacme_ca https://acme-v02.api.letsencrypt.org/directory\n",
		"\tacme_dns cloudflare {file./run/credentials/caddy.service/ws-dns-token}\n",
		"\tdynamic_dns {\n\t\tprovider cloudflare {file./run/credentials/caddy.service/ws-dns-token}\n" +
			"\t\tdomains {\n\t\t\tzadykian.work *.runner-1\n\t\t}\n\t\tip_source interface tailscale0\n\t\tversions ipv4\n\t}\n",
		"\n*.runner-1.zadykian.work {\n",
		"\t\treverse_proxy {re.guest.1}.incus:{re.guest.2} {\n", "\t\t\t\tresolvers 10.99.9.1\n",
	} {
		if !strings.Contains(text, line) {
			t.Errorf("%s lacks %q:\n%s", caddyfile, line, text)
		}
	}
	if !strings.HasPrefix(text, "# Written by github.com/zadykian/ws") {
		t.Errorf("%s has no header:\n%s", caddyfile, text)
	}
	for _, line := range []string{
		"\nConditionPathExists=" + caddySealed + "\n", "\nLoadCredentialEncrypted=ws-dns-token\n",
		"\nLogFilterPatterns=~API token .* appears invalid\n", "\nRuntimeDirectory=caddy\n",
	} {
		if dropIn := string(m.Files[caddyDropIn]); !strings.Contains(dropIn, line) {
			t.Errorf("%s lacks %q:\n%s", caddyDropIn, line, dropIn)
		}
	}
	if got := applyUnit(t, units, "service/caddy"); got != nil {
		t.Errorf("second plan %q, want none", got)
	}
}

// No site has a certificate without the token, so the role writes no Caddyfile and starts no Caddy.
// SigNoz's route waits too, as its plan would start the unit.
func TestCaddyIsOffUntilTheTokenIsSealed(t *testing.T) {
	t.Parallel()
	m := caddyMachine("box")
	delete(m.Files, caddySealed)
	units := slotUnits(t, m)
	for _, name := range []string{"service/caddy", "file/signoz-route"} {
		if got := applyUnit(t, units, name); got != nil {
			t.Errorf("%s plans %q with no token sealed, want none", name, got)
		}
	}
}

// The value reaches the Caddyfile bare, so a host of CI's takes the staging directory.
func TestCaddyAsksTheDirectoryOfTheHostsValues(t *testing.T) {
	t.Parallel()
	m := caddyMachine("box")
	m.Files[hostVars] = []byte("WS_DOMAIN: example.com\nWS_ACME_DIRECTORY: https://ca.example/directory\n")
	h, err := values.LoadHost(m, hostVars)
	if err != nil {
		t.Fatal(err)
	}
	units := loadSpecs(t, kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: h, Side: "host", Self: selfPath})
	applyUnit(t, units, "service/caddy")
	text := string(m.Files[caddyfile])
	if !strings.Contains(text, "\tacme_ca https://ca.example/directory\n") || !strings.Contains(text, "\n*.box.example.com {\n") {
		t.Errorf("%s:\n%s", caddyfile, text)
	}
}

// A run cut off before the restart leaves Caddy on the old binary: a deleted one, or the package's
// own, which the diversion renamed. Or it leaves Caddy on the old token, which nothing else of the
// unit's shows. The next run restarts it.
func TestCaddyRestartsWhereItRunsAnotherBinaryOrToken(t *testing.T) {
	t.Parallel()
	for _, runs := range []string{"/usr/bin/caddy (deleted)\ntoken", "/usr/bin/caddy.deb\ntoken", "/usr/bin/caddy\nold token"} {
		m := caddyMachine("box")
		units := slotUnits(t, m)
		applyUnit(t, units, "service/caddy")
		m.Results[caddyRuns] = effecttest.Result{Out: []byte(runs + "\n")}
		if got := applyUnit(t, units, "service/caddy"); !slices.Contains(got, "restart caddy.service") {
			t.Errorf("with %q running, plan %q; want Caddy restarted", runs, got)
		}
	}
}

// The guest is the name's first label, and the port what the request's Host holds behind it, as
// Caddy's Go regexp takes them. A name with no port matches nothing, nor does one that starts with
// no letter, as _gateway, the bridge's own address.
func TestCaddyTakesTheGuestAndThePortFromTheHost(t *testing.T) {
	t.Parallel()
	m := caddyMachine("box")
	applyUnit(t, slotUnits(t, m), "service/caddy")
	found := regexp.MustCompile(`@guest vars_regexp \{http\.request\.hostport\} (\S+)\n`).FindStringSubmatch(string(m.Files[caddyfile]))
	if found == nil {
		t.Fatalf("no matcher of a guest in:\n%s", m.Files[caddyfile])
	}
	guest := regexp.MustCompile(found[1])
	for host, want := range map[string][]string{
		"main.box.zadykian.work:8080": {"main", "8080"}, "my-box.box.zadykian.work:5173": {"my-box", "5173"},
		"main-2.box.zadykian.work:3000": {"main-2", "3000"}, "main.box.zadykian.work": nil, "main.box.zadykian.work:": nil,
		"_gateway.box.zadykian.work:8080": nil, "8080-main.box.zadykian.work:8080": nil, "main:8080": nil,
	} {
		got := guest.FindStringSubmatch(host)
		if got != nil {
			got = got[1:]
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q gives %q, want %q", host, got, want)
		}
	}
}

// The roles' routes come before the guests, so that a role's name keeps every port.
func TestCaddyImportsTheRolesRoutesBeforeTheGuests(t *testing.T) {
	t.Parallel()
	m := caddyMachine("box")
	applyUnit(t, slotUnits(t, m), "service/caddy")
	text := string(m.Files[caddyfile])
	route, guest := strings.Index(text, "\timport /etc/caddy/routes.d/*.caddy\n"), strings.Index(text, "\thandle @guest {\n")
	if route < 0 || guest < 0 || route > guest || route < strings.Index(text, "\n*.box.zadykian.work {\n") {
		t.Errorf("the import at %d, the guests at %d, want the import first in the site:\n%s", route, guest, text)
	}
}

// The host's name reaches the Caddyfile and the public record. So a name that is no DNS label fails
// the plan, as an empty one does.
func TestCaddyRefusesAHostsNameThatIsNoLabel(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"Bad_Name": `/etc/hostname holds "Bad_Name", no DNS label of lower case: rename the host with hostnamectl`,
		"":         "/etc/hostname is empty",
	} {
		m := caddyMachine(name)
		units := slotUnits(t, m)
		i := slices.IndexFunc(units, func(u kind.Unit) bool { return u.Name == "service/caddy" })
		if _, err := units[i].Step.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: plan = %v, want %q", name, err, want)
		}
		if _, ok := m.Files[caddyfile]; ok {
			t.Errorf("%q: the Caddyfile was written", name)
		}
	}
}
