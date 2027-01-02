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
	getMirrors  = "zfs get -Hp -o value referenced,refquota ws/registry/mirrors"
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

// zfsHolds is the machine whose zfs prints the dataset's referenced bytes and refquota, two lines.
// The removal leaves the dataset empty.
func zfsHolds(mirrors string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results[getMirrors] = effecttest.Result{Out: []byte(mirrors)}
	m.Results[findMirrors] = effecttest.Result{}
	m.After = map[string]map[string]effecttest.Result{
		findMirrors: {getMirrors: {Out: []byte("0\n1000\n")}},
	}
	return m
}

var twoFile, _ = values.Registry{Mirrors: []string{"docker.io", "ghcr.io"}}.File(values.Mirrors{})

// stops and starts are the calls of a wipe on twoFile's units: every mirror stops before the
// dataset is emptied, as they share it.
var (
	stops  = []string{"stop ws-registry@docker.io.service", "stop ws-registry@ghcr.io.service"}
	starts = []string{"start ws-registry@docker.io.service", "start ws-registry@ghcr.io.service"}
)

func wipe(m *effecttest.Machine, target Target, log *[]string) (*effecttest.Out, error) {
	out := &effecttest.Out{}
	u := &effecttest.Units{}
	sleep := func(context.Context, time.Duration) error { *log = append(*log, "sleep"); return nil }
	err := Wipe{M: logged{m, u, log}, U: logged{m, u, log}, Sleep: sleep}.Run(context.Background(), out, target)
	return out, err
}

// ZFS frees the removed files over the transaction groups after the removal. The units start
// once the dataset is under the mark, as a mirror's write before it would exceed the refquota.
func TestWipeStartsOnceTheSpaceIsBack(t *testing.T) {
	t.Parallel()
	m := zfsHolds("999\n1000\n")
	m.After[findMirrors] = map[string]effecttest.Result{getMirrors: {Out: []byte("990\n1000\n")}}
	var log []string
	out := &effecttest.Out{}
	u := &effecttest.Units{}
	sleep := func(context.Context, time.Duration) error {
		log = append(log, "sleep")
		m.Results[getMirrors] = effecttest.Result{Out: []byte("5\n1000\n")}
		return nil
	}
	err := Wipe{M: logged{m, u, &log}, U: logged{m, u, &log}, Sleep: sleep}.Run(context.Background(), out, TargetOf(twoFile))
	want := slices.Concat(stops, []string{findMirrors, "sleep"}, starts)
	if err != nil || !slices.Equal(log, want) {
		t.Errorf("err = %v, calls = %q, want %q", err, log, want)
	}
}

// A dataset still past the mark after the wait fails the wipe with what it holds, and its units
// start all the same.
func TestWipeFailsWhereTheSpaceStaysTaken(t *testing.T) {
	t.Parallel()
	m := zfsHolds("999\n1000\n")
	m.After[findMirrors] = map[string]effecttest.Result{getMirrors: {Out: []byte("990\n1000\n")}}
	var log []string
	_, err := wipe(m, TargetOf(twoFile), &log)
	if err == nil || !strings.Contains(err.Error(), "ws/registry/mirrors holds 990 of 1000 bytes after its wipe") {
		t.Errorf("err = %v, want the bytes that the dataset holds", err)
	}
	if n := strings.Count(strings.Join(log, "\n"), "sleep"); n != freeTries-1 {
		t.Errorf("slept %d times, want %d", n, freeTries-1)
	}
	if !slices.Equal(log[len(log)-len(starts):], starts) {
		t.Errorf("calls %q, want the mirrors' starts last", log)
	}
}

func TestWipeTargetIsTheMirrorsDataset(t *testing.T) {
	t.Parallel()
	got := TargetOf(twoFile)
	if got.Dataset != "ws/registry/mirrors" || got.Mount != MirrorsMount {
		t.Errorf("TargetOf = %+v", got)
	}
	if want := []string{"ws-registry@docker.io.service", "ws-registry@ghcr.io.service"}; !slices.Equal(got.Units, want) {
		t.Errorf("the mirrors' units = %q, want %q", got.Units, want)
	}
}

// A dataset at the mark or under it keeps its data, and no unit stops.
func TestWipeUnderTheMarkChangesNothing(t *testing.T) {
	t.Parallel()
	m := zfsHolds("800\n1000\n")
	var log []string
	out, err := wipe(m, TargetOf(twoFile), &log)
	if err != nil || len(log) != 0 || len(out.Lines) != 0 {
		t.Errorf("err = %v, calls = %q, said = %q; want nothing", err, log, out.Lines)
	}
}

// Past the mark, the units stop before the mount is emptied, and start after it, and the run says so.
func TestWipePastTheMarkStopsEmptiesStarts(t *testing.T) {
	t.Parallel()
	m := zfsHolds("801\n1000\n")
	var log []string
	out, err := wipe(m, TargetOf(twoFile), &log)
	want := slices.Concat(stops, []string{findMirrors}, starts)
	if err != nil || !slices.Equal(log, want) {
		t.Errorf("err = %v, calls = %q, want %q", err, log, want)
	}
	if len(out.Lines) != 1 || !strings.Contains(out.Lines[0], "ws/registry/mirrors holds 801 of 1000 bytes") {
		t.Errorf("said %q", out.Lines)
	}
}

// The mount stays, and what is below it goes whatever its name.
func TestWipeKeepsTheMountPoint(t *testing.T) {
	t.Parallel()
	m := zfsHolds("999\n1000\n")
	var log []string
	if _, err := wipe(m, TargetOf(twoFile), &log); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(log, findMirrors) {
		t.Errorf("calls %q lack the removal below the mount", log)
	}
	for _, c := range log {
		if strings.HasPrefix(c, "rm ") || strings.HasSuffix(c, "-delete") && !strings.Contains(c, "-mindepth 1") {
			t.Errorf("the call %q may remove the mount", c)
		}
	}
}

// A dataset that zfs does not hold fails the run and names it.
func TestWipeFailsWithoutTheDataset(t *testing.T) {
	t.Parallel()
	m := zfsHolds("")
	delete(m.Results, getMirrors)
	var log []string
	_, err := wipe(m, TargetOf(twoFile), &log)
	if err == nil || !strings.Contains(err.Error(), "ws/registry/mirrors") {
		t.Errorf("err = %v, want it to name the dataset", err)
	}
	if len(log) != 0 {
		t.Errorf("calls %q, want none", log)
	}
	for _, bad := range []string{"", "5\n", "x\n1000\n", "5\n0\n"} {
		m := zfsHolds(bad)
		if _, err := wipe(m, TargetOf(twoFile), new([]string)); err == nil {
			t.Errorf("zfs printed %q and the run passed", bad)
		}
	}
}

// A removal that fails leaves the units started, and the error names the mount.
func TestWipeStartsTheUnitAfterAFailedRemoval(t *testing.T) {
	t.Parallel()
	m := zfsHolds("999\n1000\n")
	m.Results[findMirrors] = effecttest.Result{Err: errors.New("busy")}
	var log []string
	_, err := wipe(m, TargetOf(twoFile), &log)
	if err == nil || !strings.Contains(err.Error(), "emptying "+MirrorsMount) {
		t.Errorf("err = %v", err)
	}
	if !slices.Equal(log, slices.Concat(stops, []string{findMirrors}, starts)) {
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
