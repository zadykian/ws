package incus

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const profileList = "incus profile list --format json"

func TestAMissingProfileIsCreatedUnprivilegedAndIsolated(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[profileList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus profile create ws"] = effecttest.Result{}
	changes, err := Profile(m).Plan(context.Background())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`security.privileged: "false"`, `security.nesting: "true"`, `boot.autostart: "true"`, "snapshots.schedule: '@daily'", "snapshots.expiry: 2w", `security.idmap.isolated: "true"`, `security.guestapi: "false"`, "linux.kernel_modules: ",
		"network: incusbr0", `security.mac_filtering: "true"`, `security.ipv4_filtering: "true"`, `security.ipv6_filtering: "true"`, `security.port_isolation: "true"`, "pool: ws", "path: /",
	} {
		if !strings.Contains(m.Inputs[0], want) {
			t.Errorf("the profile's YAML lacks %q:\n%s", want, m.Inputs[0])
		}
	}
	if strings.Contains(m.Inputs[0], "br_netfilter") {
		t.Errorf("the profile loads br_netfilter, which Incus's filters do without:\n%s", m.Inputs[0])
	}
}

// Each guest's proxy runs as that guest's id, so the profile, which every guest takes, holds none.
func TestTheProfileHoldsNoProxy(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[profileList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus profile create ws"] = effecttest.Result{}
	changes, err := Profile(m).Plan(context.Background())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	var profile struct {
		Devices map[string]map[string]string `yaml:"devices"`
	}
	if err := yaml.Unmarshal([]byte(m.Inputs[0]), &profile); err != nil {
		t.Fatal(err)
	}
	if got := slices.Sorted(maps.Keys(profile.Devices)); !slices.Equal(got, []string{"eth0", "root"}) {
		t.Errorf("the profile's devices = %q, want eth0 and root alone", got)
	}
}

// The VPN runs on the host, so a guest asks for none of its modules.
func TestTheProfileLoadsNoModuleOfAVPN(t *testing.T) {
	t.Parallel()
	for _, mod := range []string{"xfrm_user", "xfrm_algo", "esp4", "xfrm_interface", "nft_masq"} {
		if slices.Contains(KernelModules, mod) {
			t.Errorf("KernelModules holds %s, a module of the host's VPN: %q", mod, KernelModules)
		}
	}
}

func TestAProfileThatHoldsItsKeysIsLeftAlone(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[profileList] = effecttest.Result{Out: []byte(`[{"name":"default","config":{},"devices":{}},
{"name":"ws","description":"` + profileDescription + `","used_by":["/1.0/instances/a"],
"config":{"security.privileged":"false","security.nesting":"true","security.idmap.isolated":"true","security.guestapi":"false","linux.kernel_modules":"` + strings.Join(KernelModules, ",") + `","user.note":"x",
"boot.autostart":"true","snapshots.schedule":"@daily","snapshots.expiry":"2w"},
"devices":{"eth0":{"type":"nic","network":"incusbr0","name":"eth0","security.mac_filtering":"true","security.ipv4_filtering":"true","security.ipv6_filtering":"true","security.acls":"ws-egress,ws-ingress","security.acls.default.egress.action":"drop","security.acls.default.ingress.action":"drop","security.port_isolation":"true"},
"root":{"type":"disk","path":"/","pool":"ws"},"extra":{"type":"none"}}}]`)}
	if changes, err := Profile(m).Plan(context.Background()); err != nil || len(changes) != 0 {
		t.Errorf("changes = %v, err = %v, want none: a key and a device of the host's own stay", changes, err)
	}
}

func TestAProfileThatLostItsIsolationIsEdited(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[profileList] = effecttest.Result{Out: []byte(`[{"name":"ws","description":"` + profileDescription + `",
"config":{"security.privileged":"false","security.nesting":"true","security.idmap.isolated":"false","security.guestapi":"false","linux.kernel_modules":"` + strings.Join(KernelModules, ",") + `",
"boot.autostart":"true","snapshots.schedule":"@daily","snapshots.expiry":"2w"},
"devices":{"eth0":{"type":"nic","network":"incusbr0","name":"eth0","security.mac_filtering":"true","security.ipv4_filtering":"true","security.ipv6_filtering":"true",
"security.acls":"ws-egress,ws-ingress","security.acls.default.egress.action":"drop","security.acls.default.ingress.action":"drop"},
"root":{"type":"disk","path":"/","pool":"ws"}}}]`)}
	changes, err := Profile(m).Plan(context.Background())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	head, _, _ := strings.Cut(changes[0].String(), "\n")
	if want := "edit the profile ws: config.security.idmap.isolated, devices.eth0.security.port_isolation"; head != want {
		t.Errorf("first line = %q, want %q", head, want)
	}
}

// A guest's /dev/incus answers with its instance's config and devices, which no code of ws's
// reads. A profile that lacks the key is edited, and Incus takes /dev/incus from a running guest.
func TestAProfileThatLeavesTheGuestAPIOnIsEdited(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[profileList] = effecttest.Result{Out: []byte(`[{"name":"ws","description":"` + profileDescription + `",
"config":{"security.privileged":"false","security.nesting":"true","security.idmap.isolated":"true","linux.kernel_modules":"` + strings.Join(KernelModules, ",") + `",
"boot.autostart":"true","snapshots.schedule":"@daily","snapshots.expiry":"2w"},
"devices":{"eth0":{"type":"nic","network":"incusbr0","name":"eth0","security.mac_filtering":"true","security.ipv4_filtering":"true","security.ipv6_filtering":"true","security.acls":"ws-egress,ws-ingress","security.acls.default.egress.action":"drop","security.acls.default.ingress.action":"drop","security.port_isolation":"true"},
"root":{"type":"disk","path":"/","pool":"ws"}}}]`)}
	changes, err := Profile(m).Plan(context.Background())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "edit the profile ws: config.security.guestapi" {
		t.Errorf("first line = %q, want the guest API's key alone", head)
	}
}

// A fork's profile is a guest's less the autostart and the snapshots: the keys that a fork's own
// config cannot drop.
func TestForkProfileHoldsNoAutostartAndNoSnapshot(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[profileList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus profile create ws-fork"] = effecttest.Result{}
	changes, err := ForkProfile(m).Plan(context.Background())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"boot.autostart", "snapshots.schedule", "snapshots.expiry"} {
		if strings.Contains(m.Inputs[0], key) {
			t.Errorf("the fork's profile holds %s:\n%s", key, m.Inputs[0])
		}
	}
	for _, want := range []string{`security.idmap.isolated: "true"`, `security.guestapi: "false"`, "network: incusbr0", "pool: ws", `security.ipv4_filtering: "true"`, `security.ipv6_filtering: "true"`} {
		if !strings.Contains(m.Inputs[0], want) {
			t.Errorf("the fork's profile lacks %q:\n%s", want, m.Inputs[0])
		}
	}
}
