package daemon

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
)

// shared are the volumes that a guest shares with its forks: each one's device, what an error calls
// it, and the volume of the guest a.
var shared = []struct{ device, words, ofA string }{
	{"claude", "claude volume", "a-claude"},
	{"history", "history volume", "a-history"},
}

// forkOfA is the fork name of a, with its devices as a copy of a leaves them.
func forkOfA(name, parent, id string) Instance {
	return Instance{Name: name, Status: "Stopped", Profiles: []string{handles.ForkProfile},
		Config:  map[string]string{KeyID: id, KeyParent: parent},
		Devices: devices("a", "/run/ws/guests/"+name, 900003, "")}
}

// Each fork takes the shared volumes of its listed guest, at any depth, so that one login and one
// history serve the tree. It takes no other volume of the guest, as each fork has its own for Docker.
func TestForkTakesItsRootsSharedVolumes(t *testing.T) {
	t.Parallel()
	for _, parent := range []string{"a", "a-1", "a-3"} {
		svc, m := createHost(t, roomy, guestA(), forkOfA("a-1", "a", "900003"), forkOfA("a-3", "a-1", "900005"))
		svc.Parts = []Part{volumesPart()}
		if _, err := svc.Create(t.Context(), parent, "", ""); err != nil {
			t.Fatalf("a create from %s: %v", parent, err)
		}
		var want []string
		for _, v := range shared {
			want = append(want, v.device+",source="+v.ofA)
		}
		got := slices.DeleteFunc(slices.Clone(m.copies[0]), func(arg string) bool { return !strings.Contains(arg, ",source=") })
		if !slices.Equal(got, want) {
			t.Errorf("a create from %s lays %q, want %q alone", parent, got, want)
		}
	}
}

// A create that cannot share its guest's volumes fails with the fix before it makes room, though the
// service holds its total. It has then read the tree once and run nothing else.
func TestCreateThatCannotShareAVolumeMakesNoRoom(t *testing.T) {
	t.Parallel()
	type refusal struct {
		parent, want string
		all          []Instance
	}
	cases := []refusal{{"a-1", "the fork a-1 has no listed guest above it: remove it on the host by ws ubuntu host forks remove a-1",
		[]Instance{forkNode("a-1", "a", "Stopped", 900002, 2, "")}}}
	for _, v := range shared {
		bare, old := guestA(), forkNode("a-1", "a", "Stopped", 900002, 2, "")
		delete(bare.Devices, v.device)
		delete(old.Devices, v.device)
		cases = append(cases,
			refusal{"a", "the guest a holds no device " + v.device + ": run ws ubuntu host setup on the host",
				[]Instance{bare, forkNode("a-1", "a", "Stopped", 900002, 2, "")}},
			refusal{"a-1", "the fork a-1 predates the " + v.words + ": cut from a, or remove the fork and cut it again",
				[]Instance{guestA(), old}})
	}
	for _, c := range cases {
		all := slices.Concat(c.all, []Instance{guestB(), forkNode("b-1", "b", "Stopped", 900003, 1, "")})
		svc, m := createHost(t, Limits{Running: 8, Total: 2, Depth: 3}, all...)
		svc.Clean = func(context.Context, Node) (bool, error) { return true, nil }
		removable(m, "b-1")
		_, err := svc.Create(t.Context(), c.parent, "", "")
		if got := failIn(err).Message; got != c.want {
			t.Errorf("the caller reads %q of %v, want %q", got, err, c.want)
		}
		if want := []string{"run " + listCommand}; !slices.Equal(m.Calls, want) {
			t.Errorf("%s: the create ran %q, want %q alone", c.want, m.Calls, want)
		}
	}
}

// A fork's removal leaves the guest's shared volumes, which every fork of its tree mounts.
func TestForkRemovalKeepsTheSharedVolumes(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	fork := forkOfA("a-2", "a", "900007")
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), fork)}
	m.Results["incus storage volume list ws type=custom --format csv --columns n"] = effecttest.Result{Out: []byte("a-claude\na-docker\na-history\na-2-docker\n")}
	if err := svc.Remove(t.Context(), forkOf, false); err != nil {
		t.Fatal(err)
	}
	deleted := callsWith(m.Calls, "run incus storage volume delete ")
	if want := []string{"ws a-2-docker"}; !slices.Equal(deleted, want) {
		t.Errorf("the removal deleted the volumes %q, want %q", deleted, want)
	}
}
