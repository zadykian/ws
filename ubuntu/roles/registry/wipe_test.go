package registry

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	getCache    = "zfs get -Hp -o value referenced,refquota ws/registry/cache"
	getMirrors  = "zfs get -Hp -o value referenced,refquota ws/registry/mirrors"
	findCache   = "find /var/lib/registry/cache -mindepth 1 -delete"
	findMirrors = "find /var/lib/registry/mirrors -mindepth 1 -delete"
)

// logged records the order of the root commands and of the units' stops and starts.
type logged struct {
	effect.Machine
	effect.Units
	log *[]string
}

func (l logged) RunRoot(ctx context.Context, name string, args ...string) ([]byte, error) {
	*l.log = append(*l.log, strings.Join(append([]string{name}, args...), " "))
	return l.Machine.RunRoot(ctx, name, args...)
}

func (l logged) Stop(ctx context.Context, name string) error {
	*l.log = append(*l.log, "stop "+name)
	return l.Units.Stop(ctx, name)
}

func (l logged) Start(ctx context.Context, name string) error {
	*l.log = append(*l.log, "start "+name)
	return l.Units.Start(ctx, name)
}

// zfsHolds is the machine whose zfs prints each dataset's referenced bytes and refquota, two lines.
// A dataset's removal leaves it empty.
func zfsHolds(cache, mirrors string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results[getCache] = effecttest.Result{Out: []byte(cache)}
	m.Results[getMirrors] = effecttest.Result{Out: []byte(mirrors)}
	m.Results[findCache] = effecttest.Result{}
	m.Results[findMirrors] = effecttest.Result{}
	m.After = map[string]map[string]effecttest.Result{
		findCache:   {getCache: {Out: []byte("0\n1000\n")}},
		findMirrors: {getMirrors: {Out: []byte("0\n1000\n")}},
	}
	return m
}

var twoFile, _ = values.Registry{Mirrors: []string{"docker.io", "ghcr.io"}}.File(values.Mirrors{})

func wipe(m *effecttest.Machine, targets []Target, log *[]string) (*effecttest.Out, error) {
	out := &effecttest.Out{}
	u := &effecttest.Units{}
	sleep := func(context.Context, time.Duration) error { *log = append(*log, "sleep"); return nil }
	err := Wipe{M: logged{m, u, log}, U: logged{m, u, log}, Sleep: sleep}.Run(context.Background(), out, targets)
	return out, err
}

// ZFS frees the removed files over the transaction groups after the removal. The cache's unit starts
// once its dataset is under the mark, as a push before it would exceed the refquota.
func TestWipeStartsOnceTheSpaceIsBack(t *testing.T) {
	t.Parallel()
	m := zfsHolds("999\n1000\n", "100\n1000\n")
	m.After[findCache] = map[string]effecttest.Result{getCache: {Out: []byte("990\n1000\n")}}
	var log []string
	out := &effecttest.Out{}
	u := &effecttest.Units{}
	sleep := func(context.Context, time.Duration) error {
		log = append(log, "sleep")
		m.Results[getCache] = effecttest.Result{Out: []byte("5\n1000\n")}
		return nil
	}
	err := Wipe{M: logged{m, u, &log}, U: logged{m, u, &log}, Sleep: sleep}.Run(context.Background(), out, Targets(twoFile))
	want := []string{"stop ws-registry@cache.service", findCache, "sleep", "start ws-registry@cache.service"}
	if err != nil || !slices.Equal(log, want) {
		t.Errorf("err = %v, calls = %q, want %q", err, log, want)
	}
}

// A dataset still past the mark after the wait fails the wipe with what it holds, and its unit
// starts all the same.
func TestWipeFailsWhereTheSpaceStaysTaken(t *testing.T) {
	t.Parallel()
	m := zfsHolds("999\n1000\n", "100\n1000\n")
	m.After[findCache] = map[string]effecttest.Result{getCache: {Out: []byte("990\n1000\n")}}
	var log []string
	_, err := wipe(m, Targets(twoFile), &log)
	if err == nil || !strings.Contains(err.Error(), "ws/registry/cache holds 990 of 1000 bytes after its wipe") {
		t.Errorf("err = %v, want the bytes that the cache holds", err)
	}
	if n := strings.Count(strings.Join(log, "\n"), "sleep"); n != freeTries-1 {
		t.Errorf("slept %d times, want %d", n, freeTries-1)
	}
	if log[len(log)-1] != "start ws-registry@cache.service" {
		t.Errorf("calls %q, want the cache's start last", log)
	}
}

func TestWipeTargetsAreTheTwoDatasets(t *testing.T) {
	t.Parallel()
	got := Targets(twoFile)
	if len(got) != 2 || got[0].Dataset != "ws/registry/mirrors" || got[0].Mount != MirrorsMount || got[1].Dataset != "ws/registry/cache" || got[1].Mount != CacheMount {
		t.Fatalf("Targets = %+v", got)
	}
	if want := []string{"ws-registry@docker.io.service", "ws-registry@ghcr.io.service"}; !slices.Equal(got[0].Units, want) {
		t.Errorf("the mirrors' units = %q, want %q", got[0].Units, want)
	}
	if want := []string{"ws-registry@cache.service"}; !slices.Equal(got[1].Units, want) {
		t.Errorf("the cache's units = %q, want %q", got[1].Units, want)
	}
}

// A dataset at the mark or under it keeps its data, and no unit stops.
func TestWipeUnderTheMarkChangesNothing(t *testing.T) {
	t.Parallel()
	m := zfsHolds("800\n1000\n", "100\n1000\n")
	var log []string
	out, err := wipe(m, Targets(twoFile), &log)
	if err != nil || len(log) != 0 || len(out.Lines) != 0 {
		t.Errorf("err = %v, calls = %q, said = %q; want nothing", err, log, out.Lines)
	}
}

// Past the mark, the units stop before the mount is emptied, and start after it, and the run says so.
func TestWipePastTheMarkStopsEmptiesStarts(t *testing.T) {
	t.Parallel()
	m := zfsHolds("801\n1000\n", "100\n1000\n")
	var log []string
	out, err := wipe(m, Targets(twoFile), &log)
	want := []string{"stop ws-registry@cache.service", findCache, "start ws-registry@cache.service"}
	if err != nil || !slices.Equal(log, want) {
		t.Errorf("err = %v, calls = %q, want %q", err, log, want)
	}
	if len(out.Lines) != 1 || !strings.Contains(out.Lines[0], "ws/registry/cache holds 801 of 1000 bytes") {
		t.Errorf("said %q", out.Lines)
	}
}

// The mount stays, and what is below it goes whatever its name.
func TestWipeKeepsTheMountPoint(t *testing.T) {
	t.Parallel()
	m := zfsHolds("999\n1000\n", "100\n1000\n")
	var log []string
	if _, err := wipe(m, Targets(twoFile), &log); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(log, "find /var/lib/registry/cache -mindepth 1 -delete") {
		t.Errorf("calls %q lack the removal below the mount", log)
	}
	for _, c := range log {
		if strings.HasPrefix(c, "rm ") || strings.HasSuffix(c, "-delete") && !strings.Contains(c, "-mindepth 1") {
			t.Errorf("the call %q may remove the mount", c)
		}
	}
}

// Every mirror stops before the dataset is emptied: they share it.
func TestWipeStopsEveryMirrorBeforeEmptyingTheirDataset(t *testing.T) {
	t.Parallel()
	m := zfsHolds("1\n1000\n", "900\n1000\n")
	var log []string
	if _, err := wipe(m, Targets(twoFile), &log); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"stop ws-registry@docker.io.service", "stop ws-registry@ghcr.io.service", "find /var/lib/registry/mirrors -mindepth 1 -delete",
		"start ws-registry@docker.io.service", "start ws-registry@ghcr.io.service",
	}
	if !slices.Equal(log, want) {
		t.Errorf("calls %q, want %q", log, want)
	}
}

// A dataset that zfs does not hold fails the run and names it, and the other dataset is still checked.
func TestWipeFailsWithoutTheDataset(t *testing.T) {
	t.Parallel()
	m := zfsHolds("", "900\n1000\n")
	delete(m.Results, getCache)
	var log []string
	_, err := wipe(m, Targets(twoFile), &log)
	if err == nil || !strings.Contains(err.Error(), "ws/registry/cache") {
		t.Errorf("err = %v, want it to name the cache's dataset", err)
	}
	if !slices.Contains(log, "find /var/lib/registry/mirrors -mindepth 1 -delete") {
		t.Errorf("calls %q: the mirrors' dataset was not wiped", log)
	}
	for _, bad := range []string{"", "5\n", "x\n1000\n", "5\n0\n"} {
		m := zfsHolds(bad, "1\n1000\n")
		if _, err := wipe(m, Targets(twoFile), new([]string)); err == nil {
			t.Errorf("zfs printed %q and the run passed", bad)
		}
	}
}

// A removal that fails leaves the unit started, and the error names the mount.
func TestWipeStartsTheUnitAfterAFailedRemoval(t *testing.T) {
	t.Parallel()
	m := zfsHolds("999\n1000\n", "1\n1000\n")
	m.Results[findCache] = effecttest.Result{Err: errors.New("busy")}
	var log []string
	_, err := wipe(m, Targets(twoFile), &log)
	if err == nil || !strings.Contains(err.Error(), "emptying "+CacheMount) {
		t.Errorf("err = %v", err)
	}
	if !slices.Equal(log, []string{"stop ws-registry@cache.service", findCache, "start ws-registry@cache.service"}) {
		t.Errorf("calls %q", log)
	}
}

// The timer runs the wipe each 15 minutes from its start, and its service runs the command that
// wipes only past the mark. No OnBootSec: one already past as setup starts the timer elapses at once.
func TestWipeTimerRunsTheCommandEvery15Minutes(t *testing.T) {
	t.Parallel()
	for file, wants := range map[string][]string{
		"ws-registry-wipe.timer":   {"\nOnActiveSec=15min\n", "\nOnUnitActiveSec=15min\n", "\nWantedBy=timers.target\n"},
		"ws-registry-wipe.service": {"\nType=oneshot\n", "\nExecStart=/usr/local/bin/ws ubuntu host registry wipe\n"},
	} {
		data, err := fs.ReadFile(os.DirFS("files"), file)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(data), want) {
				t.Errorf("%s lacks %q", file, want)
			}
		}
	}
}
