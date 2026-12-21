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

// heldWith is an instance of ws's called name, which holds id where id is set.
func heldWith(name, id string) Instance {
	inst := Instance{Name: name, Profiles: []string{ProfileName}, Config: map[string]string{}}
	if id != "" {
		inst.Config[handles.IDKey] = id
	}
	return inst
}

func named(names ...string) []values.Guest {
	guests := make([]values.Guest, len(names))
	for i, n := range names {
		guests[i] = values.Guest{Name: n}
	}
	return guests
}

func TestANewGuestTakesTheLowestIDThatNoInstanceHolds(t *testing.T) {
	t.Parallel()
	held := []Instance{heldWith("a", "900002"), {Name: "foreign", Profiles: []string{"default"}, Config: map[string]string{handles.IDKey: "900003"}}}
	ids, err := guestIDs(held, named("a", "b", "c", "d"))
	if want := []int{900002, 900001, 900004, 900005}; err != nil || !slices.Equal(ids, want) {
		t.Errorf("ids = %v, err = %v, want %v", ids, err, want)
	}
}

// A guest's removal frees its id, and moves no other guest's: each keeps the id its instance holds.
func TestEachGuestKeepsItsIDWhereAnotherGoes(t *testing.T) {
	t.Parallel()
	held := []Instance{heldWith("a", "900001"), heldWith("c", "900003")}
	ids, err := guestIDs(held, named("c", "a", "d", "e"))
	if want := []int{900003, 900001, 900002, 900004}; err != nil || !slices.Equal(ids, want) {
		t.Errorf("ids = %v, err = %v, want %v", ids, err, want)
	}
}

// A stray, which the list lacks, still holds its instance and its id.
func TestAStraysIDIsNoNewGuests(t *testing.T) {
	t.Parallel()
	ids, err := guestIDs([]Instance{heldWith("old", "900001")}, named("new"))
	if err != nil || !slices.Equal(ids, []int{900002}) {
		t.Errorf("ids = %v, err = %v, want [900002]", ids, err)
	}
}

func TestAHeldGuestWithNoIDTakesTheLowestFree(t *testing.T) {
	t.Parallel()
	ids, err := guestIDs([]Instance{heldWith("a", ""), heldWith("b", "900001")}, named("a", "b"))
	if err != nil || !slices.Equal(ids, []int{900002, 900001}) {
		t.Errorf("ids = %v, err = %v, want [900002 900001]", ids, err)
	}
}

func TestAGuestsIDOutOfRangeOrSharedIsRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		held []Instance
		want string
	}{
		{"no number", []Instance{heldWith("a", "x")}, `the guest a holds user.ws.uid "x"`},
		{"the base", []Instance{heldWith("a", "900000")}, "not a number from 900001 to 999999"},
		{"root's range", []Instance{heldWith("a", "1000000")}, "not a number from 900001 to 999999"},
		{"shared", []Instance{heldWith("a", "900001"), heldWith("b", "900001")}, "the guests a and b both hold user.ws.uid 900001"},
	} {
		if _, err := guestIDs(tc.held, named("a", "b")); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestAnotherProfilesInstanceWithABadIDIsNoGuestsConcern(t *testing.T) {
	t.Parallel()
	held := []Instance{{Name: "foreign", Profiles: []string{"default"}, Config: map[string]string{handles.IDKey: "x"}}}
	if ids, err := guestIDs(held, named("a")); err != nil || !slices.Equal(ids, []int{900001}) {
		t.Errorf("ids = %v, err = %v, want [900001]", ids, err)
	}
}

// A held guest with no id gets one by an edit, which keeps its other keys.
func TestGuestsGiveAHeldGuestWithNoIDOneByAnEdit(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte(strings.Replace(heldLab(), `"user.ws.uid":"900001",`, "", 1))}
	m.Results[volumeList] = effecttest.Result{Out: []byte("[]")}
	steps, err := Guests(t.Context(), m, labAndOther(t), release, &effecttest.Out{})
	if err != nil {
		t.Fatal(err)
	}
	changes, err := chainOf(t, steps, 0)[firstInstance].Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "edit the guest lab: config.user.ws.uid" {
		t.Errorf("first line = %q", head)
	}
}

// An instance that Incus cannot read may hold any id, so none is picked. A run whose guests all
// hold theirs needs none, and goes on.
func TestNoIDIsPickedWhileAnInstanceIsUnread(t *testing.T) {
	t.Parallel()
	unread := Instance{Name: "a", Status: "Error", Stopping: true}
	for _, tc := range []struct {
		held   []Instance
		guests []values.Guest
		want   string
	}{
		{[]Instance{unread, heldWith("b", "900001")}, named("b", "a"), "incus cannot read a now, so no id is sure to be free for the guest a: run again"},
		{[]Instance{unread}, named("b"), "incus cannot read a now, so no id is sure to be free for the guest b: run again"},
	} {
		if ids, err := guestIDs(tc.held, tc.guests); err == nil || err.Error() != tc.want {
			t.Errorf("ids = %v, err = %v, want %q", ids, err, tc.want)
		}
	}
	if ids, err := guestIDs([]Instance{unread, heldWith("b", "900002")}, named("b")); err != nil || !slices.Equal(ids, []int{900002}) {
		t.Errorf("ids = %v, err = %v, want b's own", ids, err)
	}
}

// A guest that stops during a run keeps its id, though the list gives it with no config: its
// query reads the id. Without it, lab would take the lowest free, 900001, and other its 900002.
func TestGuestsKeepTheIDOfAStoppingGuest(t *testing.T) {
	t.Parallel()
	var held []json.RawMessage
	if err := json.Unmarshal([]byte(strings.Replace(heldLab(), `"user.ws.uid":"900001"`, `"user.ws.uid":"900002"`, 1)), &held); err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte(`[` + string(held[0]) + `,{"name":"lab","status":"Error"}]`)}
	m.Results["incus query /1.0/instances/lab"] = effecttest.Result{Out: held[1]}
	steps, err := Guests(t.Context(), m, labAndOther(t), release, &effecttest.Out{})
	if err != nil {
		t.Fatal(err)
	}
	changes, err := steps[0].Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(m.Files[DirsConf])), "\n")
	want := []string{"d /run/ws/guests/lab 0710 0 900002 -", "d /run/ws/guests/other 0710 0 900001 -"}
	if got := slices.DeleteFunc(lines, func(l string) bool { return strings.HasPrefix(l, "#") }); !slices.Equal(got, want) {
		t.Errorf("the file's lines = %q, want %q", got, want)
	}
}
