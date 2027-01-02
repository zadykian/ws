package registry

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/resourcetest"
	"github.com/zadykian/ws/ubuntu/handles"
)

const (
	listParent  = "zfs list -H -p -d 2 -t filesystem -o name,canmount,mountpoint ws"
	listMirrors = "zfs list -H -p -d 2 -t filesystem -o name,mountpoint,refquota,refreservation ws"
	hundredGiB  = 100 << 30
)

// held is what zfs prints of the pool's datasets: Incus's own, and these.
func held(parent, mirrors string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results[listParent] = effecttest.Result{Out: []byte("ws\ton\t/ws\nws/containers\ton\tnone\n" + parent)}
	m.Results[listMirrors] = effecttest.Result{Out: []byte("ws\t/ws\t0\t0\nws/containers\tnone\t0\t0\n" + mirrors)}
	return m
}

func TestDatasetMadeWithQuotaAndReserve(t *testing.T) {
	t.Parallel()
	m := held("", "")
	m.Results["zfs create -o canmount=off -o mountpoint=none ws/registry"] = effecttest.Result{}
	m.Results["zfs create -o mountpoint=legacy -o refquota=107374182400 -o refreservation=107374182400 ws/registry/mirrors"] = effecttest.Result{}
	got := resourcetest.Settle(t, Datasets(m, hundredGiB))
	want := []string{
		"zfs create -o canmount=off -o mountpoint=none ws/registry",
		"zfs create -o mountpoint=legacy -o refquota=107374182400 -o refreservation=107374182400 ws/registry/mirrors",
	}
	if !slices.Equal(got, want) {
		t.Errorf("changes %q, want %q", got, want)
	}
}

func TestDatasetsSetAChangedSize(t *testing.T) {
	t.Parallel()
	m := held("ws/registry\toff\tnone\n", "ws/registry/mirrors\tlegacy\t53687091200\t107374182400\n")
	m.Results["zfs set refquota=107374182400 ws/registry/mirrors"] = effecttest.Result{}
	got := resourcetest.Settle(t, Datasets(m, hundredGiB))
	want := []string{"zfs set refquota=107374182400 ws/registry/mirrors"}
	if !slices.Equal(got, want) {
		t.Errorf("changes %q, want %q", got, want)
	}
}

func TestDatasetsPlanNothingWhenHeld(t *testing.T) {
	t.Parallel()
	m := held("ws/registry\toff\tnone\n", "ws/registry/mirrors\tlegacy\t107374182400\t107374182400\n")
	if got := resourcetest.Settle(t, Datasets(m, hundredGiB)); len(got) != 0 {
		t.Errorf("changes %q, want none", got)
	}
}

// A pool that zfs cannot list fails the plan, and names the pool.
func TestDatasetsFailWithoutThePool(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	_, err := Datasets(m, hundredGiB)[0].Plan(context.Background())
	if err == nil || !strings.Contains(err.Error(), "the pool ws") {
		t.Errorf("err = %v, want it to name the pool", err)
	}
}

// The mount file names the dataset and the path that Go holds. A rename in Go that the file misses
// fails here, not on a host that mounts nothing.
func TestMountFileNamesTheDatasetAndPathOfGo(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("files/var-lib-registry-mirrors.mount")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"\nWhat=" + handles.Pool + "/" + Mirrors + "\n", "\nWhere=" + MirrorsMount + "\n"} {
		if !strings.Contains(string(text), line) {
			t.Errorf("the mount lacks %q", strings.TrimSpace(line))
		}
	}
}
