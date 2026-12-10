package incus

import (
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

func TestAStoppedGuestIsStartedAndARunningOneIsLeftAlone(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(`[{"name":"a","status":"Stopped"},{"name":"lab","status":"Stopped"},{"name":"b","status":"Running"}]`)}
	m.Results["incus start lab"] = effecttest.Result{}
	changes, err := Running{M: m, Name: "lab"}.Plan(t.Context())
	if err != nil || len(changes) != 1 || changes[0].String() != "start the guest lab" {
		t.Fatalf("changes = %v, err = %v, want the start of lab alone", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil || !slices.Contains(m.Calls, "run incus start lab") {
		t.Errorf("apply = %v, calls %q", err, m.Calls)
	}
	for _, name := range []string{"b", "missing"} {
		if changes, err := (Running{M: m, Name: name}).Plan(t.Context()); err != nil || len(changes) != 0 {
			t.Errorf("%s: changes = %v, err = %v, want none", name, changes, err)
		}
	}
}

// The fork service reads an instance's own devices, its expanded ones and its init's PID by this
// list too.
func TestInstancesReadTheDevicesAndThePID(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(`[{"name":"a","status":"Running",
		"devices":{"fork-3":{"type":"disk"}},"expanded_devices":{"eth0":{"ipv4.address":"10.100.0.10"}},
		"state":{"pid":4242}}]`)}
	all, err := Instances(t.Context(), m)
	if err != nil || len(all) != 1 {
		t.Fatalf("all = %v, err = %v, want a", all, err)
	}
	a := all[0]
	if a.Devices["fork-3"]["type"] != "disk" || a.ExpandedDevices["eth0"]["ipv4.address"] != "10.100.0.10" || a.State.PID != 4242 {
		t.Errorf("a = %+v, want its disk, its address and the PID 4242", a)
	}
}

func TestStraysAreTheInstancesOfWsThatTheListLacks(t *testing.T) {
	all := []Instance{
		{Name: "lab", Profiles: []string{"ws"}}, {Name: "old", Profiles: []string{"ws"}},
		{Name: "docker-box", Profiles: []string{"default"}},
	}
	got := Strays(all, []values.Guest{{Name: "lab"}})
	if !slices.Equal(got, []string{"old"}) {
		t.Errorf("strays = %q, want old alone: another profile's instance is no guest of ws's", got)
	}
}

// A fork names its parent, so the fork service holds it and no stray, whether it takes the profile
// ws or ws-fork.
func TestStraysSkipAFork(t *testing.T) {
	all := []Instance{
		{Name: "lab", Profiles: []string{"ws"}},
		{Name: "lab-1", Profiles: []string{"ws"}, Config: map[string]string{handles.ParentKey: "lab"}},
		{Name: "lab-2", Profiles: []string{handles.ForkProfile}, Config: map[string]string{handles.ParentKey: "lab"}},
	}
	if got := Strays(all, nil); !slices.Equal(got, []string{"lab"}) {
		t.Errorf("strays = %q, want lab alone", got)
	}
}
