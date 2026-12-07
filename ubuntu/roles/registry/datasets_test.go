package registry

import (
	"context"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/handles"
)

const (
	listParent  = "zfs list -H -p -d 2 -t filesystem -o name,canmount,mountpoint ws"
	listMirrors = "zfs list -H -p -d 2 -t filesystem -o name,mountpoint,refquota,refreservation ws"
	hundredGiB  = 100 << 30
	tenGiB      = 10 << 30
)

// settle plans each resource, as a procedure does, applies its changes, and gives their headlines.
func settle(t *testing.T, rs []resource.Resource) []string {
	t.Helper()
	var heads []string
	for _, r := range rs {
		changes, err := r.Plan(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range changes {
			heads = append(heads, step.Headline(c))
			if err := c.Apply(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
	}
	return heads
}

// held is what zfs prints of the pool's datasets: Incus's own, and these.
func held(parent, mirrors string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results[listParent] = effecttest.Result{Out: []byte("ws\ton\t/ws\nws/containers\ton\tnone\n" + parent)}
	m.Results[listMirrors] = effecttest.Result{Out: []byte("ws\t/ws\t0\t0\nws/containers\tnone\t0\t0\n" + mirrors)}
	return m
}

// The cache's dataset is the mirrors' beside its own size, which is made as they are.
func TestDatasetsMadeWithQuotaAndReserve(t *testing.T) {
	m := held("", "")
	m.Results["zfs create -o canmount=off -o mountpoint=none ws/registry"] = effecttest.Result{}
	m.Results["zfs create -o mountpoint=legacy -o refquota=107374182400 -o refreservation=107374182400 ws/registry/mirrors"] = effecttest.Result{}
	m.Results["zfs create -o mountpoint=legacy -o refquota=10737418240 -o refreservation=10737418240 ws/registry/cache"] = effecttest.Result{}
	got := settle(t, Datasets(m, hundredGiB, tenGiB))
	want := []string{
		"would run zfs create -o canmount=off -o mountpoint=none ws/registry",
		"would run zfs create -o mountpoint=legacy -o refquota=107374182400 -o refreservation=107374182400 ws/registry/mirrors",
		"would run zfs create -o mountpoint=legacy -o refquota=10737418240 -o refreservation=10737418240 ws/registry/cache",
	}
	if !slices.Equal(got, want) {
		t.Errorf("changes %q, want %q", got, want)
	}
}

func TestDatasetsSetAChangedSize(t *testing.T) {
	m := held("ws/registry\toff\tnone\n", "ws/registry/mirrors\tlegacy\t53687091200\t107374182400\nws/registry/cache\tlegacy\t10737418240\t5368709120\n")
	m.Results["zfs set refquota=107374182400 ws/registry/mirrors"] = effecttest.Result{}
	m.Results["zfs set refreservation=10737418240 ws/registry/cache"] = effecttest.Result{}
	got := settle(t, Datasets(m, hundredGiB, tenGiB))
	want := []string{"would run zfs set refquota=107374182400 ws/registry/mirrors", "would run zfs set refreservation=10737418240 ws/registry/cache"}
	if !slices.Equal(got, want) {
		t.Errorf("changes %q, want %q", got, want)
	}
}

func TestDatasetsPlanNothingWhenHeld(t *testing.T) {
	m := held("ws/registry\toff\tnone\n", "ws/registry/mirrors\tlegacy\t107374182400\t107374182400\nws/registry/cache\tlegacy\t10737418240\t10737418240\n")
	if got := settle(t, Datasets(m, hundredGiB, tenGiB)); len(got) != 0 {
		t.Errorf("changes %q, want none", got)
	}
}

// A pool that zfs cannot list fails the plan, and names the pool.
func TestDatasetsFailWithoutThePool(t *testing.T) {
	m := effecttest.NewMachine()
	_, err := Datasets(m, hundredGiB, tenGiB)[0].Plan(context.Background())
	if err == nil || !strings.Contains(err.Error(), "the pool ws") {
		t.Errorf("err = %v, want it to name the pool", err)
	}
}

// Each mount file names the dataset and the path that Go holds. A rename in Go that the files miss
// fails here, not on a host that mounts nothing.
func TestMountFilesNameTheDatasetsAndPathsOfGo(t *testing.T) {
	for file, want := range map[string][2]string{
		"var-lib-registry-mirrors.mount": {handles.Pool + "/" + Mirrors, MirrorsMount},
		"var-lib-registry-cache.mount":   {handles.Pool + "/" + Cache, CacheMount},
	} {
		text, err := fs.ReadFile(os.DirFS("files"), file)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range []string{"\nWhat=" + want[0] + "\n", "\nWhere=" + want[1] + "\n"} {
			if !strings.Contains(string(text), line) {
				t.Errorf("%s lacks %q", file, strings.TrimSpace(line))
			}
		}
	}
}
