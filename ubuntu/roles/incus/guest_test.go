package incus

import (
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	guestList  = "incus list --format json"
	guestAlias = "ws-ubuntu-26.04-20261108-0a1b2c3d"
)

// slotted is guest g in the host's slot 1, where it holds its routed address 10.99.1.G.
func slotted(g values.Guest) values.Guest {
	return g.WithHostSlot(1)
}

// launchedDevices launches g, slotted, as the guest of the id and the extra handles into a host
// that holds none, and gives the devices of the YAML that the launch took.
func launchedDevices(t *testing.T, g values.Guest, id int, extra ...handles.Handle) map[string]map[string]string {
	t.Helper()
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus launch local:"+guestAlias+" "+g.Name] = effecttest.Result{}
	changes, err := Guest(m, slotted(g), id, false, guestAlias, extra...).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("%s: changes = %v, err = %v", g.Name, changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	var guest struct {
		Devices map[string]map[string]string `yaml:"devices"`
	}
	if err := yaml.Unmarshal([]byte(m.Inputs[0]), &guest); err != nil {
		t.Fatal(err)
	}
	return guest.Devices
}

var lab = values.Guest{Name: "lab", Address: "10.100.0.10", CPU: 4, Memory: "8GiB", Disk: "200GiB", Docker: "100GiB"}

// heldGuest is what incus lists for a guest ws made. It holds the declared keys and Incus's own,
// such as volatile.* and image.*. A first object has another profile than ws's.
const heldGuest = `[{"name":"other","status":"Running","profiles":["default"]},
{"name":"lab","description":"ws's guest lab","status":"Running","architecture":"x86_64","ephemeral":false,"stateful":false,
"profiles":["ws"],"expanded_config":{"boot.autostart":"true"},
"config":{"limits.cpu":"4","limits.memory":"8GiB","user.ws.uid":"900001","cloud-init.network-config":"version: 2\n","image.os":"Ubuntu","volatile.idmap.base":"1000000","volatile.eth0.hwaddr":"00:16:3e:aa:bb:cc"},
"devices":{"eth0":{"type":"nic","network":"incusbr0","name":"eth0","host_name":"ws-lab","ipv4.address":"10.100.0.10","ipv4.routes":"10.99.1.10/32","security.mac_filtering":"true","security.acls":"ws-egress,ws-ingress","security.acls.default.egress.action":"drop","security.acls.default.ingress.action":"drop","security.port_isolation":"true"},
"root":{"type":"disk","path":"/","pool":"ws","size":"200GiB"},` + otlpJSON + `,` + sshAgentJSON + `,` + gitProxyJSON + `,` + aptCacheJSON + `,` + forkJSON + `,` + dockerJSON + `,` + claudeJSON + `}}]`

func TestAMissingGuestIsLaunchedWithItsLimitsItsNICAndItsSeed(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus launch local:"+guestAlias+" lab"] = effecttest.Result{}
	changes, err := Guest(m, slotted(lab), 900001, false, guestAlias).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "create the guest lab" {
		t.Errorf("first line = %q", head)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"profiles:\n    - ws\n", `limits.cpu: "4"`, "limits.memory: 8GiB", "host_name: ws-lab", "ipv4.address: 10.100.0.10",
		"network: incusbr0", "size: 200GiB", "pool: ws", "cloud-init.network-config: |\n", "dhcp4: true", `user.ws.uid: "900001"`,
	} {
		if !strings.Contains(m.Inputs[0], want) {
			t.Errorf("the guest's YAML lacks %q:\n%s", want, m.Inputs[0])
		}
	}
	if !strings.Contains(m.Inputs[0], "addresses: [10.99.1.10/32]") {
		t.Errorf("the seed lacks the address in the host's slot:\n%s", m.Inputs[0])
	}
}

func TestAGuestWithItsKeysIsLeftAlone(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(heldGuest)}
	if changes, err := Guest(m, slotted(lab), 900001, false, guestAlias).Plan(t.Context()); err != nil || len(changes) != 0 {
		t.Errorf("changes = %v, err = %v, want none: the seed's key and Incus's own differ from nothing", changes, err)
	}
}

func TestAGuestWithAnotherLimitIsEditedAndKeepsIncusKeys(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(heldGuest)}
	m.Results["incus config edit lab"] = effecttest.Result{}
	more := lab
	more.Memory, more.Disk = "16GiB", "300GiB"
	changes, err := Guest(m, slotted(more), 900001, false, guestAlias).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "edit the guest lab: config.limits.memory, devices.root.size" {
		t.Errorf("first line = %q", head)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"limits.memory: 16GiB", "size: 300GiB", "volatile.idmap.base", "image.os: Ubuntu", "architecture: x86_64", "volatile.eth0.hwaddr"} {
		if !strings.Contains(m.Inputs[0], want) {
			t.Errorf("the edit's YAML lacks %q:\n%s", want, m.Inputs[0])
		}
	}
	if strings.Contains(m.Inputs[0], "expanded") || strings.Contains(m.Inputs[0], "status") {
		t.Errorf("the edit sends keys that are no instance's to write:\n%s", m.Inputs[0])
	}
}

func TestAGuestWithAnotherAddressOrPortIsEdited(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(heldGuest)}
	moved := lab
	moved.Address = "10.100.0.11"
	changes, err := Guest(m, slotted(moved), 900001, false, guestAlias).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "edit the guest lab: devices.eth0.ipv4.address, devices.eth0.ipv4.routes" {
		t.Errorf("first line = %q", head)
	}
}

func TestAnInstanceOfAnotherProfileIsNoGuestOfWs(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(`[{"name":"lab","profiles":["default"]}]`)}
	if _, err := Guest(m, slotted(lab), 900001, false, guestAlias).Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "no guest of ws's") {
		t.Errorf("plan = %v, want the instance refused as no guest of ws's", err)
	}
}

func TestAGuestWithTheSwitchOnLaunchesWithNVIDIAsCardAndWithoutItNone(t *testing.T) {
	for own, want := range map[bool]bool{true: true, false: false} {
		m := effecttest.NewMachine()
		m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
		m.Results["incus launch local:"+guestAlias+" lab"] = effecttest.Result{}
		changes, err := Guest(m, slotted(lab), 900001, own, guestAlias).Plan(t.Context())
		if err != nil || len(changes) != 1 {
			t.Fatalf("switch %t: changes = %v, err = %v", own, changes, err)
		}
		if err := changes[0].Apply(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(m.Inputs[0], "type: gpu") && strings.Contains(m.Inputs[0], "vendorid: 10de"); got != want {
			t.Errorf("switch %t: the guest's YAML holds the card = %t, want %t:\n%s", own, got, want, m.Inputs[0])
		}
		if strings.Contains(m.Inputs[0], "null") {
			t.Errorf("switch %t: the YAML names a key as null:\n%s", own, m.Inputs[0])
		}
	}
}

func TestAGuestWhoseSwitchTurnsOnGetsTheCardAndKeepsItsOtherDevices(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(heldGuest)}
	m.Results["incus config edit lab"] = effecttest.Result{}
	changes, err := Guest(m, slotted(lab), 900001, true, guestAlias).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "edit the guest lab: devices.gpu" {
		t.Errorf("first line = %q", head)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"gpu:", "vendorid: 10de", "host_name: ws-lab", "volatile.idmap.base"} {
		if !strings.Contains(m.Inputs[0], want) {
			t.Errorf("the edit's YAML lacks %q:\n%s", want, m.Inputs[0])
		}
	}
}

func TestAGuestWhoseSwitchTurnsOffLosesTheCard(t *testing.T) {
	held := strings.Replace(heldGuest, `"root":{"type":"disk"`, `"gpu":{"type":"gpu","vendorid":"10de"},"root":{"type":"disk"`, 1)
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(held)}
	m.Results["incus config edit lab"] = effecttest.Result{}
	if changes, err := Guest(m, slotted(lab), 900001, true, guestAlias).Plan(t.Context()); err != nil || len(changes) != 0 {
		t.Fatalf("with the switch on: changes = %v, err = %v, want none", changes, err)
	}
	changes, err := Guest(m, slotted(lab), 900001, false, guestAlias).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "edit the guest lab: devices.gpu" {
		t.Errorf("first line = %q", head)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(m.Inputs[0], "gpu") || !strings.Contains(m.Inputs[0], "host_name: ws-lab") {
		t.Errorf("the edit's YAML keeps the card or loses the NIC:\n%s", m.Inputs[0])
	}
}

func TestAGuestInTheHostsSlotGetsItsAddressThereAsARouteOnItsNIC(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus launch local:"+guestAlias+" lab"] = effecttest.Result{}
	changes, err := Guest(m, slotted(lab), 900001, false, guestAlias).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.Inputs[0], "ipv4.routes: 10.99.1.10/32") {
		t.Errorf("the NIC lacks the route of its address in the host's slot:\n%s", m.Inputs[0])
	}
}

// resolvedWith is guest g loaded with the own values that text gives, as the host's load does.
func resolvedWith(t *testing.T, g values.Guest, text string) values.Guest {
	own, err := values.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return g.WithOwn(own)
}

func TestGuestsMakeTheInstanceOfAGuestInTheHostsSlotWithItsRoutedAddress(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results[volumeList] = effecttest.Result{Out: []byte("[]")}
	guest := resolvedWith(t, lab, "").WithHostSlot(3)
	alias, err := Image{M: m}.Alias(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	m.Results["incus launch local:"+alias+" lab"] = effecttest.Result{}
	steps, err := Guests(t.Context(), m, []values.Guest{guest}, release, &effecttest.Out{})
	if err != nil || len(steps) != firstInstance+8 {
		t.Fatalf("steps = %d, err = %v", len(steps), err)
	}
	changes, err := steps[firstInstance].Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ipv4.routes: 10.99.3.10/32", "addresses: [10.99.3.10/32]"} {
		if !strings.Contains(m.Inputs[0], want) {
			t.Errorf("the guest's YAML lacks %q:\n%s", want, m.Inputs[0])
		}
	}
}

// A guest that no load read has no own values to give, and the plan fails before it asks Incus.
func TestGuestsRefuseAGuestThatNoLoadRead(t *testing.T) {
	m := effecttest.NewMachine()
	_, err := Guests(t.Context(), m, []values.Guest{lab}, release, &effecttest.Out{})
	if err == nil || !strings.Contains(err.Error(), "not loaded") || len(m.Calls) != 0 {
		t.Errorf("err = %v, calls = %q, want the guest named as not loaded and no call", err, m.Calls)
	}
}

// A guest whose file does not read fails the plan, naming the file, before it asks Incus.
func TestGuestsRefuseAGuestWhoseFileDoesNotRead(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files["/etc/ws/guests/lab/values.yml"] = []byte("WS_NO_SUCH_KEY: 1\n")
	_, err := Guests(t.Context(), m, []values.Guest{lab.Load(m)}, release, &effecttest.Out{})
	if err == nil || !strings.Contains(err.Error(), "/etc/ws/guests/lab/values.yml: ") {
		t.Fatalf("err = %v, want the refusal naming the file", err)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "incus ") }) {
		t.Errorf("calls = %q, want none of Incus's: the plan fails before it asks", m.Calls)
	}
}
