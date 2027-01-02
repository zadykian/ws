package daemon

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// A guest's start, as at a boot, binds the roots of 40 forks by two batches, not by 40 removes and
// 40 adds.
func TestAStartedGuestBindsItsForksInBatches(t *testing.T) {
	t.Parallel()
	for name, run := range map[string]func(Part) error{
		"its event":            func(p Part) error { return p.InstanceStarted(t.Context(), "a") },
		"the parts' reconcile": func(p Part) error { return p.Reconcile(t.Context(), nil) },
	} {
		l, part, _ := startedGuest(t, 40)
		if err := run(part); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := len(l.seen()); got != 40 {
			t.Errorf("%s: a shows %d roots, want 40", name, got)
		}
		edits := devicesOf(l.Calls)
		if len(edits) != 4 || strings.Count(edits[0], " fork-") != 32 || strings.Count(edits[1], `"path"`) != 32 ||
			strings.Count(edits[2], " fork-") != 8 || strings.Count(edits[3], `"path"`) != 8 {
			t.Errorf("%s: edits = %q, want the 40 devices out and in by 32 and by 8", name, edits)
		}
		if len(l.mounted) != 0 {
			t.Errorf("%s: mounts that stayed = %v, want none", name, l.mounted)
		}
	}
}

// A create and a removal that wait on a batch go before the next. The reconcile then keeps the new
// fork's directory, and binds no root of the fork that goes.
func TestACreateAndARemovalGoBetweenTwoBatches(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		l, part, forks := startedGuest(t, 40)
		created, going := Fork{Name: "a-41", ID: 900141, Parent: "a"}, forks[39]
		var wg sync.WaitGroup
		l.patching = func(n int) {
			if n != 1 {
				return
			}
			wg.Go(func() {
				l.numbered(41)
				if err := part.Created(t.Context(), created); err != nil {
					t.Errorf("Created = %v, want no error", err)
				}
			})
			synctest.Wait()
			wg.Go(func() {
				if err := part.Removing(t.Context(), going); err != nil {
					t.Errorf("Removing = %v, want no error", err)
				}
			})
			synctest.Wait()
		}
		if err := part.Reconcile(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		wg.Wait()
		add, out := addDevice("a", created.Name, created.ID), removeDevice("a", going.ID)
		edits := devicesOf(l.Calls)
		if len(edits) != 6 || edits[2] != add || edits[3] != out || strings.Count(edits[5], `"path"`) != 7 {
			t.Errorf("edits = %q, want %q and %q between a batch of 32 and one of 7", edits, add, out)
		}
		if at := called(l.Calls, "run rmdir -- "+mountDir(created.Name)); at >= 0 {
			t.Errorf("calls hold %q, want the new fork's directory kept", l.Calls[at])
		}
		if seen := l.seen(); len(seen) != 40 || !slices.Contains(seen, created.Name) || slices.Contains(seen, going.Name) {
			t.Errorf("a shows %q, want the 39 forks that stay and the new one", seen)
		}
	})
}

// A device that Incus cannot bind fails its whole batch, which then goes one by one: the bad fork
// costs its own view alone. It needs no new list, as Incus fails each by then. A root that does not
// mount keeps its device, and holds up no other.
func TestABadForkOfABatchCostsItsOwnViewAlone(t *testing.T) {
	t.Parallel()
	l, part, _ := startedGuest(t, 5)
	l.bad = []string{"fork-102"}
	l.patching = func(int) { l.Results[listCommand] = effecttest.Result{Err: errors.New("database is locked")} }
	l.Results["mount -t zfs ws/containers/a-4 "+mountDir("a-4")] = effecttest.Result{Err: errors.New("dataset is busy")}
	err := part.InstanceStarted(t.Context(), "a")
	if err == nil || !strings.Contains(err.Error(), `device "fork-102"`) || !strings.Contains(err.Error(), "mount the root of the fork a-4") {
		t.Errorf("InstanceStarted = %v, want a-2's device and a-4's mount named", err)
	}
	if got, want := l.seen(), []string{"a-1", "a-3", "a-5"}; !slices.Equal(got, want) {
		t.Errorf("a shows %q, want %q", got, want)
	}
	if _, held := l.all[0].Devices["fork-104"]; !held {
		t.Error("a lost the device of a-4, whose root did not mount")
	}
	if patches := callsWith(l.Calls, "run "+patchStart("a")); len(patches) != 5 {
		t.Errorf("patches = %q, want one of 4 forks, then one for each", patches)
	}
	if len(l.mounted) != 0 {
		t.Errorf("mounts that stayed = %v, want none", l.mounted)
	}
}

// A remove that other writes split takes a-1's device off and stops at a-2's. Each fork then goes by
// what a still holds, so a-2 alone keeps its old device.
func TestARemoveThatStopsHalfwayCostsNoOtherView(t *testing.T) {
	t.Parallel()
	l, part, _ := startedGuest(t, 3)
	for line, msg := range map[string]string{removeDevice("a", 900101, 900102, 900103): "ETag doesn't match: 1a vs 2b",
		removeDevice("a", 900102): "device is busy"} {
		l.Results[strings.TrimPrefix(line, "run ")] = effecttest.Result{Err: errors.New(msg)}
	}
	if err := part.InstanceStarted(t.Context(), "a"); err == nil || !strings.Contains(err.Error(), "device is busy") {
		t.Errorf("InstanceStarted = %v, want the failure of a-2's remove", err)
	}
	if got, want := l.seen(), []string{"a-1", "a-3"}; !slices.Equal(got, want) {
		t.Errorf("a shows %q, want %q", got, want)
	}
	if _, held := l.all[0].Devices["fork-102"]; !held {
		t.Error("a lost the device of a-2, which Incus could not remove")
	}
}

// No root of 40 forks mounts. The pass tries each once, in two batches, and ends with their failures.
func TestAPassEndsWhereNoRootMounts(t *testing.T) {
	t.Parallel()
	l, part, _ := startedGuest(t, 40)
	l.Starts["mount -t "] = effecttest.Result{Err: errors.New("dataset is busy")}
	if err := part.InstanceStarted(t.Context(), "a"); err == nil || !strings.Contains(err.Error(), "mount the root of the fork a-40") {
		t.Errorf("InstanceStarted = %v, want the last fork's mount named", err)
	}
	if lists, edits := callsWith(l.Calls, "run "+listCommand), devicesOf(l.Calls); len(lists) != 2 || len(edits) != 0 {
		t.Errorf("lists = %d, edits = %q, want 2 lists and no edit", len(lists), edits)
	}
}

// A device that fails in the first of two batches keeps each directory, though the last batch passes.
func TestAFailedFirstBatchKeepsTheDirectories(t *testing.T) {
	t.Parallel()
	l, part, _ := startedGuest(t, 40)
	l.bad = []string{"fork-101"}
	l.Dirs[mountDir("a-99")] = 0o755
	if err := part.Reconcile(t.Context(), nil); err == nil || !strings.Contains(err.Error(), `device "fork-101"`) {
		t.Errorf("Reconcile = %v, want a-1's device named", err)
	}
	if got := len(l.seen()); got != 39 {
		t.Errorf("a shows %d roots, want 39", got)
	}
	if at := called(l.Calls, "run rmdir "); at >= 0 {
		t.Errorf("calls hold %q, want each directory kept", l.Calls[at])
	}
}

// Incus took a-2's mount down amid the batch, so a may bind the empty rootfs: a-2 alone mounts again,
// and a takes its device again.
func TestAForkWhoseMountFellInABatchIsBoundAgain(t *testing.T) {
	t.Parallel()
	l, part, _ := startedGuest(t, 3)
	umount := "umount " + mountDir("a-2")
	l.Results[umount] = effecttest.Result{Err: errors.New("exit status 32")}
	l.After = map[string]map[string]effecttest.Result{umount: {umount: {}}}
	if err := part.InstanceStarted(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	edits := devicesOf(l.Calls)
	if want := []string{removeDevice("a", 900102), addDevice("a", "a-2", 900102)}; len(edits) != 4 || !slices.Equal(edits[2:], want) {
		t.Errorf("edits = %q, want %q after the batch", edits, want)
	}
}

// The devices of forks that are gone leave a by one edit, then their directories go. One that Incus
// cannot take off keeps itself and the directories alone.
func TestReconcileDropsStraysAtOnce(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		stuck bool
		want  []string
		rmdir bool
	}{
		{"each goes", false, []string{removeDevice("a", 900101, 900102, 900103)}, true},
		{"one stays", true, []string{removeDevice("a", 900101, 900102, 900103), removeDevice("a", 900101), removeDevice("a", 900102), removeDevice("a", 900103)}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			l, part, _ := startedGuest(t, 3)
			l.all = l.all[:1]
			if c.stuck {
				for _, line := range []string{removeDevice("a", 900101, 900102, 900103), removeDevice("a", 900102)} {
					l.Results[strings.TrimPrefix(line, "run ")] = effecttest.Result{Err: errors.New("device is busy")}
				}
			}
			if err := part.Reconcile(t.Context(), nil); (err != nil) != c.stuck {
				t.Errorf("Reconcile = %v, want an error %t", err, c.stuck)
			}
			if got := devicesOf(l.Calls); !slices.Equal(got, c.want) {
				t.Errorf("devices = %q, want %q", got, c.want)
			}
			if got := called(l.Calls, "run rmdir ") >= 0; got != c.rmdir {
				t.Errorf("directories removed = %t, want %t", got, c.rmdir)
			}
		})
	}
}
