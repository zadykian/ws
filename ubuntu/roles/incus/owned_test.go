package incus

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	ownedList     = "nft -j list set bridge ws_sources owned4"
	vpnList       = "nft -j list set ip ws_guest_out vpn4"
	instancesList = "incus list --format json"
	emptyVPN      = `{"nftables":[{"set":{"name":"vpn4"}}]}`
)

// twoOwners are lab and build as the load gives them, in the host's slot 1.
var twoOwners = []values.Guest{
	slotted(values.Guest{Name: "lab", Address: "10.100.0.10"}),
	slotted(values.Guest{Name: "build", Address: "10.100.0.11"}),
}

// ownedMachine answers the two sets' lists and an incus list of the instances.
func ownedMachine(t *testing.T, owned, vpn string, all ...Instance) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results[ownedList] = effecttest.Result{Out: []byte(owned)}
	m.Results[vpnList] = effecttest.Result{Out: []byte(vpn)}
	list, err := json.Marshal(all)
	if err != nil {
		t.Fatal(err)
	}
	m.Results[instancesList] = effecttest.Result{Out: list}
	m.Results["nft -f -"] = effecttest.Result{}
	return m
}

// fork is a fork as incus lists it: its parent, its id, and its NIC's address.
func fork(name, parent, status, id, addr string) Instance {
	return Instance{Name: name, Status: status, Profiles: []string{handles.ForkProfile},
		Config:          map[string]string{handles.ParentKey: parent, handles.IDKey: id},
		ExpandedDevices: map[string]map[string]string{"eth0": {"type": "nic", "ipv4.address": addr}}}
}

// applied applies each change and returns the scripts that nft took.
func applied(t *testing.T, m *effecttest.Machine, o Owned) []string {
	changes, err := o.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range changes {
		if err := c.Apply(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	return m.Inputs
}

func TestAnEmptySetGetsEachGuestsAddressAndPort(t *testing.T) {
	m := ownedMachine(t, `{"nftables":[{"metainfo":{}},{"set":{"family":"bridge","name":"owned4","table":"ws_sources","type":["ipv4_addr","ifname"]}}]}`, emptyVPN)
	want := []string{"add element bridge ws_sources owned4 { 10.100.0.10 . \"ws-lab\", 10.99.1.10 . \"ws-lab\", 10.100.0.11 . \"ws-build\", 10.99.1.11 . \"ws-build\" }\n"}
	if got := applied(t, m, Owned{M: m, Guests: twoOwners}); !slices.Equal(got, want) {
		t.Errorf("nft got %q, want %q", got, want)
	}
}

func TestASetThatHoldsTheGuestsIsLeftAlone(t *testing.T) {
	m := ownedMachine(t, `{"nftables":[{"set":{"name":"owned4","elem":[{"concat":["10.99.1.10","ws-lab"]},{"concat":["10.99.1.11","ws-build"]},{"concat":["10.100.0.11","ws-build"]},{"concat":["10.100.0.10","ws-lab"]}]}}]}`, emptyVPN)
	if changes, err := (Owned{M: m, Guests: twoOwners}).Plan(t.Context()); err != nil || len(changes) != 0 {
		t.Errorf("changes = %v, err = %v, want none", changes, err)
	}
}

// An element is taken out by destroy, which a fork's own stop may have done first.
func TestOwnedDeletesByDestroy(t *testing.T) {
	m := ownedMachine(t, `{"nftables":[{"set":{"name":"owned4","elem":[{"concat":["10.99.1.10","ws-lab"]},{"concat":["10.99.1.11","ws-build"]},{"concat":["10.100.0.99","ws-lab"]},{"concat":["10.100.0.11","ws-build"]},{"concat":["10.100.0.50","ws-gone"]}]}}]}`, emptyVPN)
	got := applied(t, m, Owned{M: m, Guests: twoOwners})
	if len(got) != 2 || !strings.HasPrefix(got[0], "add element") || !strings.Contains(got[0], `10.100.0.10 . "ws-lab"`) {
		t.Fatalf("scripts = %q, want an add of lab first", got)
	}
	if want := "destroy element bridge ws_sources owned4 { 10.100.0.99 . \"ws-lab\", 10.100.0.50 . \"ws-gone\" }\n"; got[1] != want {
		t.Errorf("second script = %q, want %q", got[1], want)
	}
}

func TestATableThatIsNotLoadedFailsTheRun(t *testing.T) {
	m := effecttest.NewMachine()
	if _, err := (Owned{M: m, Guests: twoOwners}).Plan(t.Context()); err == nil {
		t.Errorf("plan found no error where nft could not list the set")
	}
}

const labOwned = `{"nftables":[{"set":{"name":"owned4","elem":[{"concat":["10.99.1.10","ws-lab"]},{"concat":["10.99.1.11","ws-build"]},{"concat":["10.100.0.10","ws-lab"]},{"concat":["10.100.0.11","ws-build"]}]}}]}`

// A fork's elements are the fork service's, by its own rule for vpn4. The host's run leaves each
// whose address a fork's NIC holds, running or not, and destroys one whose address none holds.
func TestOwnedLeavesTheForksElementsToTheService(t *testing.T) {
	lab := resolvedWith(t, values.Guest{Name: "lab", Address: "10.100.0.10"}, "WS_PRIVATE_NETWORK: true\n").WithHostSlot(1)
	m := ownedMachine(t, `{"nftables":[{"set":{"name":"owned4","elem":[{"concat":["10.99.1.10","ws-lab"]},{"concat":["10.99.1.11","ws-build"]},{"concat":["10.100.0.10","ws-lab"]},{"concat":["10.100.0.11","ws-build"]},{"concat":["10.100.0.20","ws-f7"]},{"concat":["10.100.0.23","ws-f10"]},{"concat":["10.100.0.50","ws-gone"]}]}}]}`,
		`{"nftables":[{"set":{"name":"vpn4","elem":["10.100.0.22","10.100.0.99"]}}]}`,
		Instance{Name: "lab", Status: "Running"}, fork("lab-1", "lab", "Running", "900007", "10.100.0.20"),
		fork("lab-1-1", "lab-1", "Running", "900008", "10.100.0.21"), fork("build-1", "build", "Running", "900009", "10.100.0.22"),
		fork("lab-2", "lab", "Stopped", "900010", "10.100.0.23"))
	want := []string{
		"destroy element bridge ws_sources owned4 { 10.100.0.50 . \"ws-gone\" }\n",
		"add element ip ws_guest_out vpn4 { 10.100.0.10 }\n",
		"destroy element ip ws_guest_out vpn4 { 10.100.0.99 }\n",
	}
	if got := applied(t, m, Owned{M: m, Guests: []values.Guest{lab, twoOwners[1]}}); !slices.Equal(got, want) {
		t.Errorf("nft got %q, want %q", got, want)
	}
}

// An element of owned4 is a fork's by its address and its port both. A stale port at a fork's
// address goes, as a fork that takes that port again could send from the address.
func TestOwnedDestroysAStalePortAtAForksAddress(t *testing.T) {
	m := ownedMachine(t, strings.Replace(labOwned, `]}}]}`, `,{"concat":["10.100.0.20","ws-f7"]},{"concat":["10.100.0.20","ws-f9"]}]}}]}`, 1), emptyVPN,
		Instance{Name: "lab", Status: "Running"}, fork("lab-1", "lab", "Running", "900009", "10.100.0.20"))
	want := []string{"destroy element bridge ws_sources owned4 { 10.100.0.20 . \"ws-f7\" }\n"}
	if got := applied(t, m, Owned{M: m, Guests: twoOwners}); !slices.Equal(got, want) {
		t.Errorf("nft got %q, want %q", got, want)
	}
}

// The sets are read before the instances: an element that a fork's start adds after the read is
// never taken out as one whose address no fork holds.
func TestOwnedReadsTheSetsBeforeTheInstances(t *testing.T) {
	m := ownedMachine(t, labOwned, emptyVPN)
	if _, err := (Owned{M: m, Guests: twoOwners}).Plan(t.Context()); err != nil {
		t.Fatal(err)
	}
	owned, vpn, list := slices.Index(m.Calls, "run "+ownedList), slices.Index(m.Calls, "run "+vpnList), slices.Index(m.Calls, "run "+instancesList)
	if owned < 0 || vpn < 0 || list < owned || list < vpn {
		t.Errorf("calls = %q, want both sets read before the instances", m.Calls)
	}
}
