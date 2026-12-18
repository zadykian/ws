package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/values"
)

// The registry's units are the host's alone: a guest reads the mirrors through its handles.
func TestRegistryIsTheHostsAlone(t *testing.T) {
	t.Parallel()
	for side, v := range sideValues(t) {
		for _, name := range []string{"tree/registry", "state/registry-datasets", "service/registry-mount", "service/registry-cache-mount", "service/registry", "state/registry-instances", "service/registry-wipe"} {
			if has := slices.Contains(specLines(t, side, v), name); has != (side == "host") {
				t.Errorf("the %s has %s = %v", side, name, has)
			}
		}
	}
}

// The binary comes after the apt cache's sockets, then the datasets and their mounts, all before
// the guests, whose setup reads the mirrors.
func TestRegistryRunsAfterTheAptCacheAndBeforeTheGuests(t *testing.T) {
	t.Parallel()
	before(t, "state/aptcache-guests", "tree/registry")
	before(t, "tree/registry", "state/registry-datasets")
	before(t, "state/incus-pool", "state/registry-datasets")
	before(t, "state/registry-datasets", "service/registry-mount")
	before(t, "service/registry-mount", "service/registry-cache-mount", "service/registry")
	before(t, "service/registry", "state/registry-instances")
	before(t, "state/registry-instances", "service/registry-wipe")
	before(t, "service/registry-wipe", "state/incus-guests")
	before(t, "state/aptcache-guests", "state/incus-guests")
}

// zpoolSize is the pool's size as zpool lists it, which a share of the pool reads.
const zpoolSize = "zpool list -H -p -o size ws"

// --check names the datasets that are due, and makes none.
func TestRegistryDatasetsCheckFailsWhereADatasetIsDue(t *testing.T) {
	t.Parallel()
	p := rootProcess()
	m := p.Machine.(*effecttest.Machine)
	m.Results[zpoolSize] = effecttest.Result{Out: []byte("107374182400\n")}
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

// A share of the pool sets each dataset's quota to its part of zpool's size, in bytes.
func TestRegistryDatasetsTakeAShare(t *testing.T) {
	t.Parallel()
	p := rootProcess()
	m := p.Machine.(*effecttest.Machine)
	m.Files[hostVars] = []byte("WS_REGISTRY: {mirror: 5%, cache: 1GiB}\n")
	m.Results[zpoolSize] = effecttest.Result{Out: []byte("107374182400\n")}
	m.Results["zfs list -H -p -d 2 -t filesystem -o name,canmount,mountpoint ws"] = effecttest.Result{Out: []byte("ws/registry\toff\tnone\n")}
	m.Results["zfs list -H -p -d 2 -t filesystem -o name,mountpoint,refquota,refreservation ws"] = effecttest.Result{Out: []byte("ws\t/ws\t0\t0\n")}
	status, _, stderr := runWs(p, "", "ubuntu", "host", "registry", "datasets", "--check")
	if status != 1 || !strings.Contains(stderr, "refquota=5368709120 -o refreservation=5368709120 ws/registry/mirrors") ||
		!strings.Contains(stderr, "refquota=1073741824 -o refreservation=1073741824 ws/registry/cache") {
		t.Errorf("status = %d, stderr = %q, want 5%% of 100 GiB and 1 GiB", status, stderr)
	}
	m.Results[zpoolSize] = effecttest.Result{Out: []byte("10737418240\n")}
	m.Files[hostVars] = []byte("WS_REGISTRY: {mirror: 5%, cache: 20GiB}\n")
	if status, _, stderr := runWs(p, "", "ubuntu", "host", "registry", "datasets", "--check"); status == 0 || !strings.Contains(stderr, "that the pool ws's 10.0 GiB can reserve") {
		t.Errorf("status = %d, stderr = %q, want sizes past the pool refused", status, stderr)
	}
}

// Sizes all in bytes are checked against the pool too, as ZFS refuses the last reservation alike.
func TestRegistryDatasetsOfBytesPastThePoolAreRefused(t *testing.T) {
	t.Parallel()
	p := rootProcess()
	m := p.Machine.(*effecttest.Machine)
	m.Files[hostVars] = []byte("WS_INCUS_GUESTS:\n  - {name: lab, address: 10.99.0.10, disk: 6GiB, docker: 2GiB}\n" +
		"WS_REGISTRY: {mirror: 1GiB, cache: 1GiB}\n")
	m.Results[zpoolSize] = effecttest.Result{Out: []byte("10737418240\n")}
	if status, _, stderr := runWs(p, "", "ubuntu", "host", "registry", "datasets", "--check"); status == 0 ||
		!strings.Contains(stderr, "take 10.0 GiB, over the 8.7 GiB that the pool ws's 10.0 GiB can reserve") {
		t.Errorf("status = %d, stderr = %q, want sizes in bytes past the pool refused", status, stderr)
	}
}

// The default values name three mirrors, each of which the check finds due, and the file for the
// guests with them. Nothing is written.
func TestRegistryInstancesCheckNamesTheDefaultMirrors(t *testing.T) {
	t.Parallel()
	p := rootProcess()
	status, _, stderr := runWs(p, "", "ubuntu", "host", "registry", "instances", "--check")
	for _, want := range []string{"start ws-registry@docker.io.service", "start ws-registry@ghcr.io.service", "start ws-registry@mcr.microsoft.com.service", values.MirrorsFile} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q: %q", want, stderr)
		}
	}
	if status != 1 || len(p.Machine.(*effecttest.Machine).Files) != 0 {
		t.Errorf("status = %d, files = %v", status, p.Machine.(*effecttest.Machine).Files)
	}
}

// A dataset under the mark is left alone, so a run by hand does what the timer does: no unit stops
// and nothing is removed. A dataset that zfs lacks fails the run and names itself.
func TestRegistryWipeUnderTheMarkChangesNothing(t *testing.T) {
	t.Parallel()
	p := rootProcess()
	m := p.Machine.(*effecttest.Machine)
	m.Results["zfs get -Hp -o value referenced,refquota ws/registry/mirrors"] = effecttest.Result{Out: []byte("10\n100\n")}
	m.Results["zfs get -Hp -o value referenced,refquota ws/registry/cache"] = effecttest.Result{Out: []byte("80\n100\n")}
	if status, _, stderr := runWs(p, "", "ubuntu", "host", "registry", "wipe"); status != 0 || stderr != "" {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
	for _, c := range m.Calls {
		if strings.Contains(c, "find ") || strings.Contains(c, "rm ") {
			t.Errorf("a run under the mark made %q", c)
		}
	}
	delete(m.Results, "zfs get -Hp -o value referenced,refquota ws/registry/cache")
	status, _, stderr := runWs(p, "", "ubuntu", "host", "registry", "wipe")
	if status != 1 || !strings.Contains(stderr, "the dataset ws/registry/cache") {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
}

// A registry that runs a binary the tree has replaced restarts through the target, whose instances
// are part of it. One that runs the tree's binary plans nothing.
func TestRegistryTargetRestartsOnANewBinary(t *testing.T) {
	t.Parallel()
	const (
		live       = `sh -c exe=$(for u in $(systemctl list-units --plain --no-legend --state=active 'ws-registry@*.service' | cut -d' ' -f1); do readlink /proc/$(systemctl show -P MainPID $u)/exe; done | sort -u); [ -n "$exe" ] || exe=$(readlink -f /usr/local/lib/ws/registry/registry); echo "$exe"`
		configured = "readlink -f /usr/local/lib/ws/registry/registry"
		binary     = "/usr/local/lib/ws/registry/registry"
	)
	m, u := effecttest.NewMachine(), &effecttest.Units{}
	m.Dirs["/etc"], m.Dirs["/etc/systemd"], m.Dirs["/etc/systemd/system"] = 0o755, 0o755, 0o755
	v, err := values.ParseHost(nil)
	if err != nil {
		t.Fatal(err)
	}
	steps := map[string]step.Step{}
	for _, unit := range loadSpecs(t, kind.Env{M: m, U: u, Out: &effecttest.Out{}, Data: v, Side: "host", Self: selfPath}) {
		steps[unit.Name] = unit.Step
	}
	p, err := steps["service/registry"].Plan(t.Context())
	if err == nil {
		err = steps["service/registry"].Apply(t.Context(), p)
	}
	if err != nil || !u.States["ws-registry.target"].Active {
		t.Fatalf("first run = %v, target %+v; want it running", err, u.States["ws-registry.target"])
	}
	m.Results[configured] = effecttest.Result{Out: []byte(binary + "\n")}
	m.Results[live] = effecttest.Result{Out: []byte(binary + "\n")}
	if got, err := planned(t, steps, "service/registry"); err != nil || got != nil {
		t.Errorf("second plan = %q, %v; want none", got, err)
	}
	m.Results[live] = effecttest.Result{Out: []byte(binary + " (deleted)\n")}
	if got, err := planned(t, steps, "service/registry"); err != nil || !slices.Contains(got, "restart ws-registry.target") {
		t.Errorf("plan on a new binary = %q, %v; want a restart of the target", got, err)
	}
}

// The wipe takes its mirrors' units from the file that setup last wrote, not from WS_REGISTRY.
// A mirror that the list dropped since still runs, so it stops. One that the list gained has no
// config yet, so it never starts.
func TestRegistryWipeTakesItsUnitsFromTheMirrorsFile(t *testing.T) {
	t.Parallel()
	p := rootProcess()
	m := p.Machine.(*effecttest.Machine)
	m.Files[values.MirrorsFile] = []byte("[[mirror]]\nupstream = 'ghcr.io'\naddress = 'http://127.0.0.1:14401'\n")
	m.Files["/etc/ws/values.yml"] = []byte("WS_REGISTRY:\n  mirrors: [quay.io]\n")
	m.Results["zfs get -Hp -o value referenced,refquota ws/registry/mirrors"] = effecttest.Result{Out: []byte("90\n100\n")}
	m.Results["zfs get -Hp -o value referenced,refquota ws/registry/cache"] = effecttest.Result{Out: []byte("10\n100\n")}
	m.Results["find /var/lib/registry/mirrors -mindepth 1 -delete"] = effecttest.Result{}
	m.After = map[string]map[string]effecttest.Result{"find /var/lib/registry/mirrors -mindepth 1 -delete": {
		"zfs get -Hp -o value referenced,refquota ws/registry/mirrors": {Out: []byte("0\n100\n")},
	}}
	// The registry's commands alone, on fake units: ws's root gives them the host's systemd.
	u := &effecttest.Units{}
	if status, _, stderr := clitest.Run(p, []*cobra.Command{newRegistryCmd(p, u)}, "", "registry", "wipe"); status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
	quay := func(call string) bool { return strings.Contains(call, "quay.io") }
	if !slices.Contains(u.Calls, "stop ws-registry@ghcr.io.service") || slices.ContainsFunc(u.Calls, quay) {
		t.Errorf("calls = %q, want the file's unit and not the list's", u.Calls)
	}
}
