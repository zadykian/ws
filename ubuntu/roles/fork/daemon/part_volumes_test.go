package daemon

import (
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
		svc.Parts = []Part{volumesPart(svc)}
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

// A guest that lacks a shared volume's device fails the create before it makes any volume or copy.
func TestCreateFailsWhereTheRootLacksASharedVolume(t *testing.T) {
	t.Parallel()
	for _, v := range shared {
		svc, m, _ := lifecycleHost(t)
		copyResults(t, m)
		a := guestA()
		delete(a.Devices, v.device)
		m.Results[listCommand] = effecttest.Result{Out: instanceList(t, a)}
		err := svc.Copy(t.Context(), nodeOf(a), forkOf)
		want := "the guest a holds no device " + v.device + ": run ws ubuntu host setup on the host"
		if got := failIn(err).Message; got != want {
			t.Errorf("the caller reads %q of %v, want %q", got, err, want)
		}
		if len(m.copies) != 0 || called(m.Calls, "run incus storage volume create") >= 0 {
			t.Errorf("no %s: copies %q, calls %q: the create made something", v.words, m.copies, m.Calls)
		}
	}
}

// A fork that predates a shared volume holds no device of it, so a cut from it names the fix: Incus
// would refuse a device that the copied parent lacks.
func TestCutFailsFromAForkThatLacksASharedVolume(t *testing.T) {
	t.Parallel()
	for _, v := range shared {
		svc, m, _ := lifecycleHost(t)
		copyResults(t, m)
		old := forkOfA("a-1", "a", "900003")
		delete(old.Devices, v.device)
		m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), old)}
		err := svc.Copy(t.Context(), nodeOf(old), forkOf)
		want := "the fork a-1 predates the " + v.words + ": cut from a, or remove the fork and cut it again"
		if got := failIn(err).Message; got != want {
			t.Errorf("the caller reads %q of %v, want %q", got, err, want)
		}
		if len(m.copies) != 0 || called(m.Calls, "run incus storage volume create") >= 0 {
			t.Errorf("no %s: copies %q, calls %q: the cut made something", v.words, m.copies, m.Calls)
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
