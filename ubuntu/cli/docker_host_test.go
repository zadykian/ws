package cli

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

// A host holds the DNS rule where a ufw routes, and not the forward policy that a guest needs
// where no ufw does.
func TestHostHoldsTheDNSRuleAndNoForwardPolicy(t *testing.T) {
	t.Parallel()
	host := specLines(t, "host", values.DefaultHost())
	if !slices.Contains(host, "state/docker-dns") {
		t.Error("the host lacks state/docker-dns")
	}
	if slices.Contains(host, "state/docker-forward-policy") {
		t.Error("the host holds the forward policy of a guest")
	}
}

func TestHostLetsDockersContainersAskTheResolver(t *testing.T) {
	t.Parallel()
	got, err := planned(t, loadHost(t, kind.Env{M: effecttest.NewMachine()}, values.DefaultHost()), "state/docker-dns")
	want := []string{
		"ufw allow in on docker0 from any to 172.17.0.1 port 53",
		"ufw allow in on br-+ from any to 172.17.0.1 port 53",
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("plan = %q, %v, want %q", got, err, want)
	}
}

// The rule is in before Docker starts, so that no container asks the resolver before it may.
func TestHostLetsTheResolverInBeforeDockerStarts(t *testing.T) {
	t.Parallel()
	names := specLines(t, "host", values.DefaultHost())
	rule, start := slices.Index(names, "state/docker-dns"), slices.Index(names, "service/docker")
	if rule < 0 || start < 0 || rule > start {
		t.Errorf("state/docker-dns at %d, service/docker at %d; want the rule first", rule, start)
	}
}

// The first run on a bare-metal host grows root from the installer's 100 GiB to 124 GiB. The build
// cache takes its shares of the grown root, so that a second run leaves Docker alone.
func TestHostsBuildCacheIsSizedForTheGrownRoot(t *testing.T) {
	t.Parallel()
	const (
		size = "stat -f -c %S %b /var/lib/docker"
		lvm  = asRoot + selfPath + " ubuntu host incus lvm"
	)
	m := dockerMachine()
	m.Results[size] = effecttest.Result{Out: []byte("4096 26214400\n")}
	m.Results[lvm+" --check"] = effecttest.Result{Err: errors.New("to do")}
	m.Results[lvm] = effecttest.Result{}
	m.After = map[string]map[string]effecttest.Result{lvm: {
		lvm + " --check": {},
		size:             {Out: []byte("4096 32505856\n")},
	}}
	units := loadHost(t, kind.Env{M: m}, values.DefaultHost())
	for _, u := range units {
		if u.Name == "state/incus-lvm" || u.Name == "service/docker" {
			applyUnit(t, units, u.Name)
		}
	}
	for _, limit := range []string{`"reservedSpace": "13GB"`, `"maxUsedSpace": "100GB"`, `"minFreeSpace": "25GB"`} {
		if got := string(m.Files[dockerDaemon]); !strings.Contains(got, limit) {
			t.Errorf("%s lacks %s:\n%s", dockerDaemon, limit, got)
		}
	}
	if got := applyUnit(t, units, "service/docker"); got != nil {
		t.Errorf("a second run plans %q, want none", got)
	}
}
