package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The registry's units are the host's alone: a guest reads the mirrors through its handles.
func TestRegistryIsTheHostsAlone(t *testing.T) {
	for side, v := range sideValues(t) {
		for _, name := range []string{"tree/registry", "state/registry-datasets", "service/registry-mount"} {
			if has := slices.Contains(specLines(t, side, v), name); has != (side == "host") {
				t.Errorf("the %s has %s = %v", side, name, has)
			}
		}
	}
}

// The binary comes after the apt cache's sockets, then the datasets and their mount, all before the
// guests, whose setup reads the mirrors.
func TestRegistryRunsAfterTheAptCacheAndBeforeTheGuests(t *testing.T) {
	before(t, "state/aptcache-guests", "tree/registry")
	before(t, "tree/registry", "state/registry-datasets")
	before(t, "state/incus-pool", "state/registry-datasets")
	before(t, "state/registry-datasets", "service/registry-mount")
}

// --check names the datasets that are due, and makes none.
func TestRegistryDatasetsCheckFailsWhereADatasetIsDue(t *testing.T) {
	p := rootProcess()
	m := p.Machine.(*effecttest.Machine)
	m.Results["zfs list -H -p -d 2 -t filesystem -o name,canmount,mountpoint ws"] = effecttest.Result{Out: []byte("ws\ton\t/ws\n")}
	m.Results["zfs list -H -p -d 2 -t filesystem -o name,mountpoint,refquota,refreservation ws"] = effecttest.Result{Out: []byte("ws\t/ws\t0\t0\n")}
	status, _, stderr := runWs(p, "", "ubuntu", "host", "registry", "datasets", "--check")
	if status != 1 || !strings.Contains(stderr, "zfs create -o canmount=off -o mountpoint=none ws/registry") {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
	for _, c := range m.Calls {
		if strings.Contains(c, "zfs create") {
			t.Errorf("--check ran %s", c)
		}
	}
}
