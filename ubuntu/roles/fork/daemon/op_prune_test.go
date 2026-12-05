package daemon

import (
	"strings"
	"testing"
	"time"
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

// A fork that a create's room holds fails its own prune alone: the prune goes on past it.
func TestPruneGoesPastAFailure(t *testing.T) {
	svc, m := pruneHost(t, checked(forkNode("a-1", "a", "Stopped", 900002, 1, ""), true),
		checked(forkNode("a-2", "a", "Stopped", 900003, 2, ""), true))
	svc.creating.removing = map[string]bool{"a-2": true}
	reply, err := svc.Prune(t.Context())
	if failIn(err).Code != "busy" || !strings.Contains(err.Error(), "a-2") || strings.Join(deletes(m.Calls), " ") != "a-1" ||
		strings.Join(reply.Removed, " ") != "a-1" {
		t.Errorf("Prune = %+v, %v, deleted %q, want a-1 removed and a-2's failure", reply, err, deletes(m.Calls))
	}
}

// Only the host's root prunes: a guest's call is refused before the prune runs.
func TestPruneIsRootsAlone(t *testing.T) {
	call := &Call{Caller: Caller{Name: "a"}, Tree: treeOf(t, family(t))}
	if _, err := pruneOp().run(call, nil); failIn(err).Code != "root-only" {
		t.Errorf("a guest's prune = %v, want root-only", err)
	}
}
