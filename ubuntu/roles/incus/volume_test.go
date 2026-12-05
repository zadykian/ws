package incus

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// volumeList is the command that reads the pool's custom volumes.
const volumeList = "incus storage volume list ws type=custom --format json"

const heldVolume = `[{"name":"lab-docker","type":"custom","description":"ws's Docker data of lab","config":{"size":"100GiB","volatile.uuid":"a1"}}]`

func TestDockerVolumeIsCreatedWithASizeAndNoSchedule(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[volumeList] = effecttest.Result{Out: []byte("[]")}
	m.Results["incus storage volume create ws lab-docker"] = effecttest.Result{}
	changes, err := DockerVolume(m, lab).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "create the storage volume lab-docker" {
		t.Errorf("first line = %q", head)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if want := "config:\n    size: 100GiB\ndescription: ws's Docker data of lab\n"; m.Inputs[0] != want {
		t.Errorf("the volume's YAML = %q, want %q: a size and no schedule", m.Inputs[0], want)
	}
}

func TestDockerVolumeListsCustomVolumesAlone(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[volumeList] = effecttest.Result{Out: []byte(heldVolume)}
	if changes, err := DockerVolume(m, lab).Plan(t.Context()); err != nil || len(changes) != 0 {
		t.Errorf("changes = %v, err = %v, want none for a held volume", changes, err)
	}
	if !slices.Contains(m.Calls, "run "+volumeList) {
		t.Errorf("calls %q lack the list of custom volumes", m.Calls)
	}
}

func TestDockerVolumeGrowsByAnEdit(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[volumeList] = effecttest.Result{Out: []byte(heldVolume)}
	m.Results["incus storage volume edit ws lab-docker"] = effecttest.Result{}
	more := lab
	more.Docker = "200GiB"
	changes, err := DockerVolume(m, more).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "edit the storage volume lab-docker: config.size" {
		t.Errorf("first line = %q", head)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"size: 200GiB", "volatile.uuid: a1"} {
		if !strings.Contains(m.Inputs[0], want) {
			t.Errorf("the edit's YAML lacks %q:\n%s", want, m.Inputs[0])
		}
	}
}

func TestDockerVolumeDropsASnapshotSchedule(t *testing.T) {
	m := effecttest.NewMachine()
	held := strings.Replace(heldVolume, `"volatile.uuid"`, `"snapshots.schedule":"@daily","volatile.uuid"`, 1)
	m.Results[volumeList] = effecttest.Result{Out: []byte(held)}
	m.Results["incus storage volume edit ws lab-docker"] = effecttest.Result{}
	changes, err := DockerVolume(m, lab).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(m.Inputs[0], "snapshots.schedule") || !strings.Contains(m.Inputs[0], "volatile.uuid") {
		t.Errorf("the edit's YAML = %q, want the schedule dropped and Incus's keys kept", m.Inputs[0])
	}
}

func TestRemoveVolumeDeletesAHeldVolumeAndSkipsAMissingOne(t *testing.T) {
	const names = "incus storage volume list ws type=custom --format csv --columns n"
	m := effecttest.NewMachine()
	m.Results[names] = effecttest.Result{Out: []byte("build-docker\nlab-docker\n")}
	m.Results["incus storage volume delete ws lab-docker"] = effecttest.Result{}
	if err := RemoveVolume(t.Context(), m, "lab-docker"); err != nil {
		t.Fatal(err)
	}
	if err := RemoveVolume(t.Context(), m, "gone-docker"); err != nil {
		t.Fatal(err)
	}
	if got := slices.DeleteFunc(slices.Clone(m.Calls), func(c string) bool { return c == "run "+names }); !slices.Equal(got, []string{"run incus storage volume delete ws lab-docker"}) {
		t.Errorf("calls = %q, want the delete of lab-docker alone", got)
	}
}
