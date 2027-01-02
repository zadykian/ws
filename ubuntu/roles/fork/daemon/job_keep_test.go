package daemon

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// keepT0 is the time of a keepHost, past a keep of 14 days of a stop on 2026-12-04.
var keepT0 = time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)

// keepHost is removeHost with a keep of 14 days at keepT0, and the journal's lines.
func keepHost(t *testing.T, forks ...Instance) (*Service, *copying, *[]string) {
	svc, m := removeHost(t, forks...)
	svc.limits.Idle, svc.limits.Keep = time.Hour, 14*24*time.Hour
	svc.Now = func() time.Time { return keepT0 }
	logs := &[]string{}
	svc.Log = func(l string) { *logs = append(*logs, l) }
	return svc, m, logs
}

// keptLines returns the forks that the journal names as kept, in their order, each with its reason.
func keptLines(logs []string) []string { return callsWith(logs, "fork: kept ") }

// The pass removes a clean fork stopped past keep. It keeps one with work, one stopped outside the
// service, one stopped since keep, one that runs, and one that holds a fork.
func TestKeepPassRemovesTheCleanPastKeep(t *testing.T) {
	t.Parallel()
	recent := checked(forkNode("a-3", "a", "Stopped", 900004, 3, ""), true)
	recent.Config[KeyStopped] = "2026-12-19T10:00:00Z"
	running := checked(forkNode("a-4", "a", "Running", 900005, 4, ""), true)
	svc, m, logs := keepHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true),
		checked(forkNode("a-2", "a", "Stopped", 900003, 2, ""), false), recent, running,
		forkNode("a-5", "a", "Stopped", 900006, 5, ""),
		checked(forkNode("a-6", "a", "Stopped", 900007, 6, ""), true), checked(forkNode("a-6-1", "a-6", "Stopped", 900008, 7, ""), false))
	svc.passKeep(t.Context(), &keepPace{})
	if got := deletes(m.Calls); !slices.Equal(got, []string{"a-1"}) {
		t.Fatalf("deletes = %q, want a-1 alone", got)
	}
	if !slices.ContainsFunc(*logs, func(l string) bool { return strings.Contains(l, "removed a-1") }) {
		t.Errorf("logs = %q, want a-1's removal", *logs)
	}
	want := []string{"a-6-1 past WS_FORKS keep, as it holds work",
		"a-5 past WS_FORKS keep, as it is unchecked: no stop of the service checked it", "a-2 past WS_FORKS keep, as it holds work"}
	if got := keptLines(*logs); !slices.Equal(got, want) {
		t.Errorf("kept %q, want %q", got, want)
	}
	if called(m.Calls, "run incus start") >= 0 {
		t.Errorf("calls = %q, want no fork started", m.Calls)
	}
}

// The pass lists the forks once for all that stay, as a list costs more with each fork. Here stay two
// with work, an unchecked one, and a clean one that holds a fork.
func TestKeepPassListsOnceForTheForksThatStay(t *testing.T) {
	t.Parallel()
	svc, m, logs := keepHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), false),
		forkNode("a-2", "a", "Stopped", 900003, 2, ""), checked(forkNode("a-3", "a", "Stopped", 900004, 3, ""), true),
		checked(forkNode("a-3-1", "a-3", "Stopped", 900005, 4, ""), false))
	svc.passKeep(t.Context(), &keepPace{})
	if got := callsWith(m.Calls, "run "+listCommand); len(got) != 1 {
		t.Errorf("%d lists, want one", len(got))
	}
	if got := keptLines(*logs); len(got) != 3 {
		t.Errorf("kept %q, want a-3-1, a-2 and a-1", got)
	}
}

// A clean fork goes in the same pass as the last fork made from it.
func TestKeepPassRemovesAParentAfterItsChild(t *testing.T) {
	t.Parallel()
	parent := checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true)
	svc, m, _ := keepHost(t, parent, checked(forkNode("a-1-1", "a-1", "Stopped", 900003, 2, ""), true))
	svc.reader.M = &listing{copying: m, during: func() {
		if len(deletes(m.Calls)) > 0 {
			m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), parent)}
		}
	}}
	svc.passKeep(t.Context(), &keepPace{})
	if got := deletes(m.Calls); !slices.Equal(got, []string{"a-1-1", "a-1"}) {
		t.Errorf("deletes = %q, want a-1-1, then a-1", got)
	}
}

// A fork that root started and stopped since its stop's check stays, by Incus's last start, which
// postdates the answer. The service's own start does not. A copy that root made of a fork stays
// too: it holds the fork's answer, and no start.
func TestKeepPassKeepsAForkStartedOutside(t *testing.T) {
	t.Parallel()
	outside := checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true)
	outside.LastUsed = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	inside := checked(forkNode("a-2", "a", "Stopped", 900003, 2, ""), true)
	inside.LastUsed = time.Date(2026, 12, 4, 10, 0, 30, 0, time.UTC)
	copied := checked(forkNode("a-3", "a", "Stopped", 900004, 3, ""), true)
	copied.LastUsed = time.Unix(0, 0).UTC()
	svc, m, logs := keepHost(t, outside, inside, copied)
	svc.passKeep(t.Context(), &keepPace{})
	if got := deletes(m.Calls); !slices.Equal(got, []string{"a-2"}) {
		t.Errorf("deletes = %q, want a-2 alone", got)
	}
	if got := strings.Join(keptLines(*logs), "\n"); strings.Count(got, "it is unchecked") != 2 {
		t.Errorf("kept %q, want a-1 and a-3 unchecked", got)
	}
}

// A fork whose removal fails keeps none after it from the pass, and the journal holds each cause.
func TestKeepPassGoesPastAFailure(t *testing.T) {
	t.Parallel()
	svc, m, logs := keepHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true),
		checked(forkNode("a-2", "a", "Stopped", 900003, 2, ""), true), checked(forkNode("a-3", "a", "Stopped", 900004, 3, ""), true))
	svc.inFlight.removing = map[string]bool{"a-2": true}
	m.Results["incus delete --force a-3"] = effecttest.Result{Err: errors.New("exit status 1: busy device")}
	svc.passKeep(t.Context(), &keepPace{})
	logged := strings.Join(*logs, "\n")
	if !strings.Contains(logged, "removed a-1") || !strings.Contains(logged, "busy device") || !strings.Contains(logged, "a-2 is being removed") {
		t.Errorf("logs = %q, want a-1 removed and the causes of a-3 and a-2", *logs)
	}
}

// A keep of 0 or less, as limits that hold none, removes no fork.
func TestKeepPassReadsAKeepOfZeroOrLessAsNever(t *testing.T) {
	t.Parallel()
	for _, keep := range []time.Duration{0, -time.Hour} {
		svc, m, _ := keepHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true))
		svc.limits.Keep = keep
		if svc.passKeep(t.Context(), &keepPace{}); len(deletes(m.Calls)) > 0 {
			t.Errorf("keep %v: deleted %q, want the fork kept", keep, deletes(m.Calls))
		}
	}
}

// A removal that runs as the service stops goes on to its end, and the pass takes no fork after it.
func TestKeepRemovalOutlivesTheService(t *testing.T) {
	t.Parallel()
	svc, m, logs := keepHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true),
		checked(forkNode("a-2", "a", "Stopped", 900003, 2, ""), true))
	ctx, cancel := context.WithCancel(t.Context())
	svc.M = &cutting{copying: m, at: "delete", cancel: cancel}
	svc.passKeep(ctx, &keepPace{})
	if got := deletes(m.Calls); !slices.Equal(got, []string{"a-2"}) {
		t.Errorf("deletes = %q, want a-2 alone", got)
	}
	if len(*logs) != 1 || !strings.Contains((*logs)[0], "removed a-2") {
		t.Errorf("logs = %q, want a-2's removal alone", *logs)
	}
}

// listing runs during at each list of the forks but the first skip. The pass's first list finds the
// forks, and each later one runs under the locks of a fork.
type listing struct {
	*copying
	skip   int
	during func()
}

func (c *listing) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if strings.Join(append([]string{name}, args...), " ") == listCommand {
		if c.skip--; c.skip < 0 {
			c.during()
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return c.copying.Run(ctx, name, args...)
}

// A fork made from a clean one while the pass waited for its locks keeps it. The turn holds the
// parent's own locks alone, so that a command in the new fork goes on.
func TestKeepPassLeavesTheChildFree(t *testing.T) {
	t.Parallel()
	parent := checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true)
	svc, m, _ := keepHost(t, parent)
	held := map[string]bool{}
	svc.reader.M = &listing{copying: m, skip: 1, during: func() {
		m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), parent, forkNode("a-1-1", "a-1", "Running", 900003, 2, ""))}
		for what, k := range map[string]*keyedLock{"fork": &svc.forkLocks, "child": &svc.childLocks} {
			k.mu.Lock()
			for name := range k.names {
				held[what+" "+name] = true
			}
			k.mu.Unlock()
		}
	}}
	svc.passKeep(t.Context(), &keepPace{})
	if want := map[string]bool{"fork a-1": true, "child a-1": true}; !maps.Equal(held, want) {
		t.Errorf("locks held = %v, want %v", held, want)
	}
	if got := deletes(m.Calls); len(got) > 0 {
		t.Errorf("deletes = %q, want a-1 kept, as it holds a fork", got)
	}
}

// A fork that ran and stopped again while the pass waited for its locks stays for a new keep.
func TestKeepPassLooksAgainUnderTheLocks(t *testing.T) {
	t.Parallel()
	svc, m, _ := keepHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true))
	svc.reader.M = &listing{copying: m, skip: 1, during: func() {
		again := checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true)
		again.Config[KeyStopped] = keepT0.Add(-time.Minute).Format(time.RFC3339)
		m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), again)}
	}}
	svc.passKeep(t.Context(), &keepPace{})
	if got := deletes(m.Calls); len(got) > 0 {
		t.Errorf("deletes = %q, want a-1 kept, as it stopped a minute ago", got)
	}
}

// The service's end before a removal began, as the pass reads the forks, is no failure: the journal
// tells of none.
func TestKeepPassEndsQuietlyWithTheService(t *testing.T) {
	t.Parallel()
	for skip := range 2 {
		svc, m, logs := keepHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true))
		ctx, cancel := context.WithCancel(t.Context())
		svc.reader.M = &listing{copying: m, skip: skip, during: cancel}
		svc.passKeep(ctx, &keepPace{})
		if got := deletes(m.Calls); len(got) > 0 || len(*logs) > 0 {
			t.Errorf("ended at list %d: deletes = %q, logs = %q, want neither", skip+1, got, *logs)
		}
	}
}

func TestKeepBounds(t *testing.T) {
	t.Parallel()
	for keep, want := range map[time.Duration]time.Duration{
		40 * time.Second: 10 * time.Second, 4 * time.Hour: time.Hour, 14 * 24 * time.Hour: time.Hour,
	} {
		if got := keepEvery(keep); got != want {
			t.Errorf("keepEvery(%s) = %s, want %s", keep, got, want)
		}
	}
}

// The service's loop turns each minute here, and the pass runs at the first turn, then once an hour.
// So a removal that fails repeats once an hour, and the journal names a fork that stays once a day.
func TestKeepPassKeepsItsOwnPace(t *testing.T) {
	t.Parallel()
	svc, m, logs := keepHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true),
		checked(forkNode("a-2", "a", "Stopped", 900003, 2, ""), false))
	m.Results["incus delete --force a-1"] = effecttest.Result{Err: errors.New("exit status 1: busy device")}
	synctest.Test(t, func(t *testing.T) {
		began := time.Now()
		svc.Now = func() time.Time { return keepT0.Add(time.Since(began)) }
		for _, tc := range []struct {
			until          time.Duration
			removals, kept int
		}{{time.Minute, 1, 1}, {time.Hour, 1, 1}, {time.Hour + time.Minute, 2, 1}, {24 * time.Hour, 24, 1}, {24*time.Hour + time.Minute, 25, 2}} {
			m.Calls, *logs = nil, nil
			ctx, cancel := context.WithTimeout(t.Context(), tc.until+time.Second)
			svc.watchIdle(ctx)
			cancel()
			if removals, kept := len(deletes(m.Calls)), len(keptLines(*logs)); removals != tc.removals || kept != tc.kept {
				t.Errorf("after %s: %d removals tried, a-2 named %d times, want %d and %d", tc.until, removals, kept, tc.removals, tc.kept)
			}
		}
	})
}
