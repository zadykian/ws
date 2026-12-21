package daemon

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// writing is the machine whose list shows what incus config set wrote to the fork, and that its
// stop ended it. It refuses a write of the guard's answer where refuse is set.
type writing struct {
	*copying
	t      *testing.T
	fork   Instance
	refuse bool
}

func (w *writing) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	line := name + " " + strings.Join(args, " ")
	if !strings.HasPrefix(line, "incus config set "+w.fork.Name+" ") {
		out, err := w.copying.Run(ctx, name, args...)
		if err == nil && strings.HasPrefix(line, "incus stop ") {
			w.fork.Status = "Stopped"
			w.show()
		}
		return out, err
	}
	w.Calls = append(w.Calls, "run "+line)
	if w.refuse && slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, KeyGuard+"=") }) {
		return nil, effecttest.ExitError(1)
	}
	for _, kv := range args[3:] {
		k, v, _ := strings.Cut(kv, "=")
		w.fork.Config[k] = v
	}
	w.show()
	return nil, nil
}

// show makes incus list print the fork as the writes left it.
func (w *writing) show() {
	w.Results[listCommand] = effecttest.Result{Out: instanceList(w.t, guestA(), w.fork)}
}

// writingHost is a service over guest a and its fork a-2, born at born, which runs since, and
// whose commands started in /src. The clock stands at now.
func writingHost(t *testing.T, now *time.Time) (*Service, *writing) {
	t.Helper()
	fork := forkNode("a-2", "a", "Running", 900007, 1, "")
	fork.Config[KeyBorn], fork.Config[KeyDirs], fork.LastUsed = born.Format(time.RFC3339), `["/src"]`, born
	svc, m := removeHost(t, fork)
	repoAt(m.Machine, []string{"/src"}, "0", "")
	w := &writing{copying: m, t: t, fork: fork}
	svc.M, svc.Now = w, func() time.Time { return *now }
	return svc, w
}

// keptNow is the answer that the list's fork a-2 keeps.
func keptNow(t *testing.T, svc *Service) Guard {
	t.Helper()
	tree, err := svc.reader.Tree(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	n, _ := tree.Node("a-2")
	return kept(n)
}

// A stop checks the fork while it runs, and writes the answer and the stop's time at once after
// Incus stopped it.
func TestStopKeepsItsAnswer(t *testing.T) {
	t.Parallel()
	now := born.Add(time.Hour)
	svc, w := writingHost(t, &now)
	w.Results["incus stop --timeout 30 a-2"] = effecttest.Result{}
	if err := svc.Stop(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	check, stop, write := called(w.Calls, "stream "+gitLine("/src", "status")), called(w.Calls, "run incus stop"), called(w.Calls, "run "+stopWrite("a-2", now))
	if check < 0 || stop < check || write < stop {
		t.Errorf("calls = %q, want the check, the stop, then %q", w.Calls, stopWrite("a-2", now))
	}
	if sets := callsWith(w.Calls, "run incus config set "); len(sets) != 1 {
		t.Errorf("writes = %q, want one", sets)
	}
	if g := keptNow(t, svc); !g.Clean {
		t.Errorf("kept = %+v, want clean", g)
	}
}

// The check of a stop that failed says nothing of the work that the fork did after it. So where the
// next stop cannot write what it found, a removal keeps the fork.
func TestRemoveTrustsNoAnswerOfAFailedStop(t *testing.T) {
	t.Parallel()
	now := born.Add(time.Hour)
	svc, w := writingHost(t, &now)
	if err := svc.Stop(t.Context(), forkOf); err == nil {
		t.Fatal("the stop passed, though Incus refused it")
	}
	if sets := callsWith(w.Calls, "run incus config set "); len(sets) > 0 {
		t.Errorf("writes = %q, want none of a stop that failed", sets)
	}
	now = born.Add(2 * time.Hour)
	repoAt(w.Machine, []string{"/src"}, "2", "")
	w.refuse, w.Results["incus stop --timeout 30 a-2"] = true, effecttest.Result{}
	if err := svc.Stop(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	_, err := svc.RemoveForks(t.Context(), wire.RemoveRequest{Name: "a-2"})
	if failIn(err).Code != "guarded" || len(deletes(w.Calls)) > 0 {
		t.Errorf("RemoveForks = %v, deleted %q, want a refusal and a-2 kept", err, deletes(w.Calls))
	}
}

// A stop that could not write its answer leaves the clean one of the stop before it, which the
// start between them made stale.
func TestAnUnwrittenStopLeavesTheForkUnchecked(t *testing.T) {
	t.Parallel()
	now := born.Add(time.Hour)
	svc, w := writingHost(t, &now)
	w.Results["incus stop --timeout 30 a-2"] = effecttest.Result{}
	if err := svc.Stop(t.Context(), forkOf); err != nil || !keptNow(t, svc).Clean {
		t.Fatalf("Stop = %v, kept %+v, want a clean answer", err, keptNow(t, svc))
	}
	now = born.Add(3 * time.Hour)
	w.fork.Status, w.fork.LastUsed, w.refuse = "Running", born.Add(2*time.Hour), true
	w.show()
	var journal []string
	svc.Log = func(l string) { journal = append(journal, l) }
	if err := svc.Stop(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if g := keptNow(t, svc); !g.Unchecked || g.Clean {
		t.Errorf("kept = %+v, want unchecked", g)
	}
	if !strings.Contains(strings.Join(journal, "\n"), "a-2 is stopped, but its stop is not written") {
		t.Errorf("journal = %q, want the write that failed", journal)
	}
}

// A removal's stop writes its time alone, as the fork goes.
func TestRemovalKeepsNoAnswer(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	startResults(t, m, "10.99.0.50")
	if err := svc.Remove(t.Context(), forkOf, true); err != nil {
		t.Fatal(err)
	}
	stop, write := called(m.Calls, "run incus stop --timeout 30 a-2"), called(m.Calls, "run incus config set a-2 "+KeyStopped+"=2026-12-05T11:00:00Z")
	if sets := callsWith(m.Calls, "run incus config set "); stop < 0 || write < stop || len(sets) != 1 {
		t.Errorf("calls = %q, want a stop, then its time and no answer", m.Calls)
	}
}

// A removal waits for the hooks of an event of its fork, as the push of ws, before it stops it. The
// event of its delete then reconciles nothing, as the service stopped the fork itself.
func TestRemovalWaitsForAnEventsHooks(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		svc, m := removeHost(t, forkNode("a-1", "a", "Running", 900002, 1, ""))
		m.Results["incus stop --timeout 30 a-1"] = effecttest.Result{}
		c := &counting{}
		svc.Parts = []Part{c.part()}
		release, _ := svc.events.hold("a-1")
		done := make(chan error, 1)
		go func() { done <- svc.Remove(t.Context(), Fork{Name: "a-1", ID: 900002, Parent: "a"}, true) }()
		synctest.Wait()
		if called(m.Calls, "run incus stop") >= 0 {
			t.Errorf("calls = %q, want no stop beside the event's hooks", m.Calls)
		}
		release()
		if err := <-done; err != nil || len(deletes(m.Calls)) != 1 {
			t.Errorf("Remove = %v, deleted %q, want a-1", err, deletes(m.Calls))
		}
		svc.event(t.Context(), eventLine("instance-deleted", "a-1"))
		svc.wg.Wait()
		if _, n := c.seen(); n != 0 {
			t.Errorf("reconciled %d times, want none", n)
		}
	})
}
