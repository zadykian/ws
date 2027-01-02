package incus

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/fault"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

func TestAStoppedGuestIsStartedAndARunningOneIsLeftAlone(t *testing.T) {
	t.Parallel()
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

// Incus still reads a stopping guest as running, so the run stops here, before an exec that fails.
// The mark alone says so, whatever the query gives.
func TestAStoppingGuestFailsTheRun(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]effecttest.Result{
		"a query that reads Running": {Out: []byte(`{"name":"lab","status":"Running","config":{"user.ws.uid":"900001"}}`)},
		"a query that fails":         {Err: errors.New("incus: the daemon is down")},
	} {
		m := effecttest.NewMachine()
		m.Results[guestList] = effecttest.Result{Out: []byte(`[{"name":"lab","status":"Error"},{"name":"b","status":"Stopped"}]`)}
		m.Results["incus query /1.0/instances/lab"] = answer
		if changes, err := (Running{M: m, Name: "lab"}).Plan(t.Context()); err == nil || err.Error() != "the guest lab is stopping: run again" {
			t.Errorf("%s: changes = %v, err = %v, want the stop named", name, changes, err)
		}
		if changes, err := (Running{M: m, Name: "b"}).Plan(t.Context()); err != nil || len(changes) != 1 {
			t.Errorf("%s: b: changes = %v, err = %v, want its start: another guest's stop is no fault of it", name, changes, err)
		}
	}
}

// The fork service reads an instance's own devices and its expanded ones by this list too.
func TestInstancesReadTheDevices(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(`[{"name":"a","status":"Running",
		"devices":{"fork-3":{"type":"disk"}},"expanded_devices":{"eth0":{"ipv4.address":"10.99.0.10"}}}]`)}
	all, err := Instances(t.Context(), m)
	if err != nil || len(all) != 1 {
		t.Fatalf("all = %v, err = %v, want a", all, err)
	}
	if a := all[0]; a.Devices["fork-3"]["type"] != "disk" || a.ExpandedDevices["eth0"]["ipv4.address"] != "10.99.0.10" {
		t.Errorf("a = %+v, want its disk and its address", a)
	}
}

func TestStraysAreTheInstancesOfWsThatTheListLacks(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	all := []Instance{
		{Name: "lab", Profiles: []string{"ws"}},
		{Name: "lab-1", Profiles: []string{"ws"}, Config: map[string]string{handles.ParentKey: "lab"}},
		{Name: "lab-2", Profiles: []string{handles.ForkProfile}, Config: map[string]string{handles.ParentKey: "lab"}},
	}
	if got := Strays(all, nil); !slices.Equal(got, []string{"lab"}) {
		t.Errorf("strays = %q, want lab alone", got)
	}
}

// A guest is stale where its newest snapshot, and its own create, are both past two days. A new
// guest with none passes.
func TestStaleNamesTheGuestsWithNoFreshSnapshot(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	ago := func(h int) time.Time { return now.Add(-time.Duration(h) * time.Hour) }
	guest := func(name string, created int, snapshots ...Snapshot) Full {
		return Full{Instance: Instance{Name: name, CreatedAt: ago(created)}, Snapshots: snapshots}
	}
	all := []Full{
		guest("fresh", 500, Snapshot{Name: "snap0", CreatedAt: ago(400)}, Snapshot{Name: "snap1", CreatedAt: ago(20)}),
		guest("old", 500, Snapshot{Name: "snap0", CreatedAt: ago(72)}),
		guest("newborn", 24), guest("orphan", 72), guest("nil", 10),
	}
	got := Stale(all, []string{"fresh", "old", "newborn", "orphan", "nil", "gone"}, now)
	want := []fault.Fault{
		{Subject: "old", Text: "old: its newest snapshot is 72 hours old"},
		{Subject: "orphan", Text: "orphan: no snapshot, 72 hours after its create"}, {Subject: "gone", Text: "gone: no instance"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("stale = %q, want %q", got, want)
	}
	if got := Stale(all, []string{"fresh"}, ago(-28)); len(got) != 0 {
		t.Errorf("stale at 48 hours = %q, want none: the age is a bound", got)
	}
	if got := Stale(all, []string{"fresh"}, ago(-29)); !slices.Equal(got, []fault.Fault{{Subject: "fresh", Text: "fresh: its newest snapshot is 49 hours old"}}) {
		t.Errorf("stale a day later = %q, want fresh's snapshot past 48 hours", got)
	}
}

// A full read gives the instance of that very name, with its create, its snapshots, which may be
// null, and its init's PID. One that Incus lacks is not held, and a failed read is an error.
func TestReadFullGivesOneInstancesSnapshotsAndPID(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["incus list name=a --format json"] = effecttest.Result{Out: []byte(`[{"name":"A","state":{"pid":7}},
		{"name":"a","status":"Running","created_at":"2026-12-01T10:00:00Z",
		"snapshots":[{"name":"snap0","created_at":"2026-12-12T00:00:05.123Z"}],"state":{"pid":4242}}]`)}
	m.Results["incus list name=b --format json"] = effecttest.Result{Out: []byte(`[{"name":"b","status":"Stopped","snapshots":null,"state":null}]`)}
	m.Results["incus list name=gone --format json"] = effecttest.Result{Out: []byte(`[]`)}
	m.Results["incus list name=bad --format json"] = effecttest.Result{Out: []byte("Error\n")}
	a, held, err := ReadFull(t.Context(), m, "a")
	if err != nil || !held || a.State.PID != 4242 || a.CreatedAt.Day() != 1 || len(a.Snapshots) != 1 || a.Snapshots[0].Name != "snap0" || a.Snapshots[0].CreatedAt.Day() != 12 {
		t.Errorf("a = %+v, %v, %v, want its create, its snapshot and the PID 4242", a, held, err)
	}
	if b, held, err := ReadFull(t.Context(), m, "b"); err != nil || !held || b.Snapshots != nil || b.State.PID != 0 {
		t.Errorf("b = %+v, %v, %v, want it held with no snapshot and no PID", b, held, err)
	}
	if one, held, err := ReadFull(t.Context(), m, "gone"); err != nil || held {
		t.Errorf("gone = %+v, %v, %v, want none", one, held, err)
	}
	for _, name := range []string{"bad", "unanswered"} {
		if pid, err := Init(t.Context(), m, name); err == nil {
			t.Errorf("Init of %s = %d, want the read's error", name, pid)
		}
	}
}

// Incus gives an instance that stops in part, with neither its snapshots nor its create, so the check
// names that and claims no age.
func TestStaleNamesAGuestReadInPart(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["incus list name=lab --format json"] = effecttest.Result{Out: []byte(`[{"name":"lab","status":"Error"}]`)}
	lab, held, err := ReadFull(t.Context(), m, "lab")
	if err != nil || !held {
		t.Fatalf("lab = %+v, %v, %v, want it held", lab, held, err)
	}
	want := []fault.Fault{{Subject: "lab", Text: "lab: incus cannot read its snapshots now, as while it stops: run again"}}
	if got := Stale([]Full{lab}, []string{"lab"}, time.Now()); !slices.Equal(got, want) {
		t.Errorf("stale = %q, want %q", got, want)
	}
}

// incusd lists an instance whose state it cannot render, as during its stop, by its name and the
// status Error alone. Its query reads it less its state and snapshots, and one that fails leaves
// the entry as listed.
func TestInstancesReadAStoppingInstanceByItsQuery(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(`[{"name":"a","status":"Running","config":{"user.ws.uid":"900001"}},
		{"name":"b","status":"Error","config":null},{"name":"c","status":"Error"},
		{"name":"d","status":"Error","config":{"user.ws.uid":"900004"}}]`)}
	m.Results["incus query /1.0/instances/b"] = effecttest.Result{Out: []byte(`{"name":"b","status":"Running",
		"profiles":["ws"],"config":{"user.ws.uid":"900002"}}`)}
	all, err := Instances(t.Context(), m)
	if err != nil || len(all) != 4 {
		t.Fatalf("all = %v, err = %v, want a, b, c and d", all, err)
	}
	if b := all[1]; !b.Stopping || b.Status != "Running" || b.Config[handles.IDKey] != "900002" || !slices.Equal(b.Profiles, []string{"ws"}) {
		t.Errorf("b = %+v, want it as its query reads it, marked as stopping", b)
	}
	if c := all[2]; !c.Stopping || c.Name != "c" || c.Status != "Error" || c.Config != nil {
		t.Errorf("c = %+v, want it as listed and marked as stopping, as its query failed", c)
	}
	if all[0].Stopping || all[3].Stopping {
		t.Errorf("a = %+v, d = %+v, want no mark: the list gives each with its config", all[0], all[3])
	}
	want := []string{"run " + guestList, "run incus query /1.0/instances/b", "run incus query /1.0/instances/c"}
	if !slices.Equal(m.Calls, want) {
		t.Errorf("calls = %q, want %q: an entry with its config is not read again", m.Calls, want)
	}
}
