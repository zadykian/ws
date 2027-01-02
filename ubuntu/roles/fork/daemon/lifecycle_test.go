package daemon

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/ubuntu/handles"
)

// copyArgs runs a create of a-2 that goes well, and returns incus copy's arguments.
func copyArgs(t *testing.T) []string {
	t.Helper()
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	if err := svc.Copy(t.Context(), nodeOf(guestA()), nodeOf(guestA()), forkOf); err != nil {
		t.Fatal(err)
	}
	if len(m.copies) != 1 {
		t.Fatalf("copies = %q, want one", m.copies)
	}
	return m.copies[0]
}

// The copy clones the running parent with no snapshot, on the fork's profile, with its own keys.
// It drops the parent's address and its vendor-data.
func TestCopyFlagsDropTheParentsAddressAndVendorData(t *testing.T) {
	t.Parallel()
	args := strings.Join(copyArgs(t), "\x00")
	for _, want := range []string{
		"copy\x00a\x00a-2\x00--instance-only\x00-p\x00ws-fork",
		"-d\x00eth0,ipv4.address=\x00", "-d\x00eth0,host_name=ws-f7\x00",
		"-c\x00cloud-init.vendor-data=#cloud-config\x00",
		"-c\x00user.ws.uid=900007\x00", "-c\x00user.ws.parent=a\x00", "-c\x00user.ws.label=fix\x00",
		"-c\x00user.ws.seq=0\x00", "-c\x00user.ws.born=\x00", "-c\x00user.ws.dir=/src\x00",
		"-c\x00user.ws.guard=\x00", "-c\x00user.ws.stopped=\x00",
	} {
		if !strings.Contains(args+"\x00", want) {
			t.Errorf("incus copy lacks %q:\n%q", want, strings.Split(args, "\x00"))
		}
	}
}

// Incus copies each key of the parent, so a fork of a fork that names no directory drops the
// parent's.
func TestACopyTakesNoDirectoryOfItsParent(t *testing.T) {
	t.Parallel()
	svc, _, _ := lifecycleHost(t)
	parent := Node{Name: "a-1", State: State{ID: 900003, Parent: "a", Dir: "/src"}}
	plan := &CopyPlan{Guest: nodeOf(guestA()), Parent: parent, Config: map[string]string{}, Devices: map[string]map[string]string{}}
	if err := identityPart(svc).Copy(t.Context(), plan, Fork{Name: "a-1-1", ID: 900008, Parent: "a-1"}); err != nil {
		t.Fatal(err)
	}
	if args := plan.args("a-1-1"); !slices.Contains(args, "user.ws.dir=") {
		t.Errorf("incus copy = %q, want user.ws.dir emptied", args)
	}
}

// The copy changes the NIC's port and address alone, so a fork's NIC holds its parent's filters and
// ACLs.
func TestCopyKeepsTheNICsFilters(t *testing.T) {
	t.Parallel()
	var changed []string
	for _, a := range copyArgs(t) {
		if kv, ok := strings.CutPrefix(a, nic+","); ok {
			changed = append(changed, kv)
		}
	}
	if want := []string{"host_name=ws-f7", "ipv4.address="}; !slices.Equal(changed, want) {
		t.Errorf("incus copy changes %q of the NIC, want %q", changed, want)
	}
}

// A fork's fork device leads to its own directory as its id, and its tcp devices take its id. Its
// other sockets lead to its root ancestor's as that one's id, a fork of a fork's too.
func TestForkDevicesLeadToTheRootAncestor(t *testing.T) {
	t.Parallel()
	svc, _, _ := lifecycleHost(t)
	a := nodeOf(guestA())
	a1 := Node{Name: "a-1", State: State{ID: 900003, Parent: "a"}, Devices: map[string]map[string]string{}}
	plan1 := &CopyPlan{Guest: a, Parent: a, Config: map[string]string{}, Devices: map[string]map[string]string{}}
	if err := identityPart(svc).Copy(t.Context(), plan1, Fork{Name: "a-1", ID: 900003, Parent: "a"}); err != nil {
		t.Fatal(err)
	}
	a1.Devices = copied(a, plan1)
	for _, tc := range []struct {
		parent Node
		fork   Fork
	}{
		{a, Fork{Name: "a-2", ID: 900007, Parent: "a"}},
		{a1, Fork{Name: "a-1-1", ID: 900008, Parent: "a-1"}},
	} {
		plan := &CopyPlan{Guest: a, Parent: tc.parent, Config: map[string]string{}, Devices: map[string]map[string]string{}}
		if err := identityPart(svc).Copy(t.Context(), plan, tc.fork); err != nil {
			t.Fatal(err)
		}
		devs := copied(tc.parent, plan)
		own := "900007"
		if tc.fork.ID == 900008 {
			own = "900008"
		}
		for dev, want := range map[string][3]string{
			"fork":          {"unix:/run/ws/guests/" + tc.fork.Name + "/fork.sock", own, own},
			"otlp":          {"tcp:" + handles.GuestsIntake, own, own},
			"ssh-agent":     {"unix:/run/ws/guests/a/ssh-agent.sock", "900001", "900001"},
			"git-proxy-git": {"unix:/run/ws/guests/a/git-proxy-git.sock", "900001", "900001"},
		} {
			d := devs[dev]
			if got := [3]string{d["connect"], d["security.uid"], d["security.gid"]}; got != want {
				t.Errorf("%s of %s = %q, want %q", dev, tc.fork.Name, got, want)
			}
		}
	}
}

// The copy takes the parent's limits and GPU as they are: no flag names them.
func TestCopyKeepsLimitsAndGPU(t *testing.T) {
	t.Parallel()
	for _, a := range copyArgs(t) {
		if strings.HasPrefix(a, "limits.") || strings.HasPrefix(a, "gpu,") {
			t.Errorf("incus copy changes %s, which the fork takes from its parent", a)
		}
	}
}

// The Docker volume is made before the copy, unreserved and of the parent's size, and the copy's
// device names it.
func TestCreateMakesAnUnreservedDockerVolumeFirst(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	if err := svc.Copy(t.Context(), nodeOf(guestA()), nodeOf(guestA()), forkOf); err != nil {
		t.Fatal(err)
	}
	made := called(m.Calls, "run incus storage volume create ws a-2-docker size=8GiB zfs.reserve_space=false")
	if made < 0 || made > called(m.Calls, "run incus copy") {
		t.Errorf("calls = %q, want the volume made before the copy", m.Calls)
	}
	if !slices.Contains(m.copies[0], "docker,source=a-2-docker") {
		t.Errorf("incus copy = %q, want the device on the fork's volume", m.copies[0])
	}
}

// Incus reserves a copy's root by its device's size, so the copy takes none. The root is
// unreserved after it, and takes the parent's quota last.
func TestCreateUnreservesTheRootBeforeItsQuota(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	if err := svc.Copy(t.Context(), nodeOf(guestA()), nodeOf(guestA()), forkOf); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.copies[0], "root,size=") {
		t.Errorf("incus copy = %q, want a root with no size", m.copies[0])
	}
	copied := called(m.Calls, "run incus copy")
	unreserved := called(m.Calls, "run incus storage volume set ws container/a-2 zfs.reserve_space=false")
	sized := called(m.Calls, "run incus config device set a-2 root size=24GiB")
	if copied >= unreserved || unreserved >= sized {
		t.Errorf("calls = %q, want the copy, the root unreserved, then its quota", m.Calls)
	}
}

// A parent whose root holds no size gives its fork none: the copy names no root, and no quota
// follows.
func TestCreateLeavesARootWithNoSizeAlone(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	parent := nodeOf(guestA())
	parent.Devices = maps.Clone(parent.Devices)
	parent.Devices["root"] = map[string]string{"type": "disk", "path": "/", "pool": "ws"}
	if err := svc.Copy(t.Context(), nodeOf(guestA()), parent, forkOf); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(m.copies[0], func(a string) bool { return strings.HasPrefix(a, "root,") }) {
		t.Errorf("incus copy = %q, want no root", m.copies[0])
	}
	if called(m.Calls, "run incus config device set a-2 root") >= 0 {
		t.Errorf("calls = %q, want no quota set", m.Calls)
	}
}

// A clone keeps the parent's machine-id, so the fork gets a new one before its first boot.
func TestCreateWritesANewMachineID(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	if err := svc.Copy(t.Context(), nodeOf(guestA()), nodeOf(guestA()), forkOf); err != nil {
		t.Fatal(err)
	}
	if len(m.Inputs) < 1 || !regexp.MustCompile(`^[0-9a-f]{32}\n$`).MatchString(m.Inputs[0]) {
		t.Errorf("inputs = %q, want the machine-id first", m.Inputs)
	}
}

// A create that goes well leaves the fork's directory, root's with its id as the group, and its
// listener.
func TestCreateListensForTheFork(t *testing.T) {
	t.Parallel()
	svc, m, f := lifecycleHost(t)
	copyResults(t, m)
	if err := svc.Copy(t.Context(), nodeOf(guestA()), nodeOf(guestA()), forkOf); err != nil {
		t.Fatal(err)
	}
	if m.Dirs[forkDir(svc)] != 0o710 || m.Owners[forkDir(svc)] != [2]int{0, 900007} {
		t.Errorf("the directory is %o, %v", m.Dirs[forkDir(svc)], m.Owners[forkDir(svc)])
	}
	if _, ok := f.paths[forkDir(svc)+"/fork.sock"]; !ok {
		t.Errorf("listeners %v, want the fork's", f.paths)
	}
}

// copied returns the devices of the fork as the copy leaves them: the parent's, with the plan's
// keys laid over.
func copied(parent Node, plan *CopyPlan) map[string]map[string]string {
	out := map[string]map[string]string{}
	for name, dev := range parent.Devices {
		out[name] = maps.Clone(dev)
		maps.Copy(out[name], plan.Devices[name])
	}
	return out
}
