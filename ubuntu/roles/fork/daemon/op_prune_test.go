package daemon

import (
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/client"
)

// pruneHost is removeHost with keep of 14 days, at 2026-12-20, past keep of a stop on 2026-12-04.
func pruneHost(t *testing.T, forks ...Instance) (*Service, *copying) {
	svc, m := removeHost(t, forks...)
	svc.limits.Keep = 14 * 24 * time.Hour
	svc.Now = func() time.Time { return time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC) }
	return svc, m
}

// A prune removes a clean fork stopped past keep. It keeps one with work, one stopped outside the
// service, one stopped since keep, one that runs, and one that holds a fork.
func TestPruneRemovesTheCleanPastKeep(t *testing.T) {
	t.Parallel()
	recent := checked(forkNode("a-3", "a", "Stopped", 900004, 3, ""), true)
	recent.Config[KeyStopped] = "2026-12-19T10:00:00Z"
	running := checked(forkNode("a-4", "a", "Running", 900005, 4, ""), true)
	svc, m := pruneHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true),
		checked(forkNode("a-2", "a", "Stopped", 900003, 2, ""), false), recent, running,
		forkNode("a-5", "a", "Stopped", 900006, 5, ""),
		checked(forkNode("a-6", "a", "Stopped", 900007, 6, ""), true), checked(forkNode("a-6-1", "a-6", "Stopped", 900008, 7, ""), false))
	reply, err := svc.Prune(t.Context())
	if err != nil || strings.Join(reply.Removed, " ") != "a-1" || strings.Join(deletes(m.Calls), " ") != "a-1" {
		t.Fatalf("Prune = %+v, %v, deleted %q, want a-1 alone", reply, err, deletes(m.Calls))
	}
	var kept []string
	for _, w := range reply.Kept {
		kept = append(kept, w.Name)
	}
	if strings.Join(kept, " ") != "a-6-1 a-5 a-2" || !reply.Kept[1].Unchecked {
		t.Errorf("kept %+v, want a-6-1 and a-2 with work, a-5 unchecked", reply.Kept)
	}
	if called(m.Calls, "run incus start") >= 0 {
		t.Errorf("calls = %q, want no fork started", m.Calls)
	}
}

// A fork that root started and stopped since its stop's check stays, by Incus's last start, which
// postdates the answer. The service's own start does not. A copy that root made of a fork stays
// too: it holds the fork's answer, and no start.
func TestPruneKeepsAForkStartedOutside(t *testing.T) {
	t.Parallel()
	outside := checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true)
	outside.LastUsed = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	inside := checked(forkNode("a-2", "a", "Stopped", 900003, 2, ""), true)
	inside.LastUsed = time.Date(2026, 12, 4, 10, 0, 30, 0, time.UTC)
	copied := checked(forkNode("a-3", "a", "Stopped", 900004, 3, ""), true)
	copied.LastUsed = time.Unix(0, 0).UTC()
	svc, m := pruneHost(t, outside, inside, copied)
	reply, err := svc.Prune(t.Context())
	if err != nil || strings.Join(deletes(m.Calls), " ") != "a-2" || len(reply.Kept) != 2 ||
		!reply.Kept[0].Unchecked || !reply.Kept[1].Unchecked {
		t.Errorf("Prune = %+v, %v, deleted %q, want a-2 removed, a-1 and a-3 kept unchecked", reply, err, deletes(m.Calls))
	}
}

// A fork that fails its own prune keeps none after it from the prune. The client sees the fail
// alone, so it names the forks gone, and the journal holds each failure's cause.
func TestPruneGoesPastAFailure(t *testing.T) {
	t.Parallel()
	svc, m := pruneHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true),
		checked(forkNode("a-2", "a", "Stopped", 900003, 2, ""), true), checked(forkNode("a-3", "a", "Stopped", 900004, 3, ""), true))
	svc.inFlight.removing = map[string]bool{"a-2": true}
	m.Results["incus delete --force a-3"] = effecttest.Result{Err: errors.New("exit status 1: busy device")}
	var mu sync.Mutex
	var journal []string
	svc.Log = func(l string) { mu.Lock(); defer mu.Unlock(); journal = append(journal, l) }
	_, err := client.Prune(t.Context(), serveRoot(t, svc))
	mu.Lock()
	defer mu.Unlock()
	logged := strings.Join(journal, "\n")
	if !strings.Contains(fmt.Sprint(err), "removed a-1, then the prune failed at a-3, a-2") ||
		!strings.Contains(logged, "busy device") || !strings.Contains(logged, "a-2 is being removed") {
		t.Errorf("Prune = %v, journal %q, want a-1 removed and the causes of a-3 and a-2 logged", err, journal)
	}
}

// A keep past a duration's range loads as 0 or less, as 106752d does: the prune keeps each fork.
func TestPruneReadsAKeepOfZeroOrLessAsNever(t *testing.T) {
	t.Parallel()
	for _, keep := range []time.Duration{0, -time.Hour} {
		svc, m := pruneHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true))
		svc.limits.Keep = keep
		if reply, err := svc.Prune(t.Context()); err != nil || len(reply.Removed) > 0 || len(deletes(m.Calls)) > 0 {
			t.Errorf("keep %v: Prune = %+v, %v, deleted %q, want the fork kept", keep, reply, err, deletes(m.Calls))
		}
	}
}

// serveRoot serves one call of root's on a socket, and returns its path.
func serveRoot(t *testing.T, svc *Service) string {
	sock := filepath.Join(t.TempDir(), "root.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		if conn, err := l.Accept(); err == nil {
			svc.handle(conn, Caller{Root: true})
		}
	}()
	return sock
}

// Only the host's root prunes: a guest's call is refused before the prune runs.
func TestPruneIsRootsAlone(t *testing.T) {
	t.Parallel()
	call := &Call{Caller: Caller{Name: "a"}, Tree: treeOf(t, family(t))}
	if _, err := pruneOp().run(call, nil); failIn(err).Code != "root-only" {
		t.Errorf("a guest's prune = %v, want root-only", err)
	}
}
