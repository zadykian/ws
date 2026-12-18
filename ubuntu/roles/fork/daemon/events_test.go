package daemon

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	incusrole "github.com/zadykian/ws/ubuntu/roles/incus"
)

// counting is a part that records each Started hook that runs, and each Reconcile.
type counting struct {
	mu         sync.Mutex
	ran        []string
	reconciled int
}

func (c *counting) part() Part {
	started := func(_ context.Context, f Fork) error {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.ran = append(c.ran, "started "+f.Name)
		return nil
	}
	return Part{Name: "counting", Started: started, Reconcile: func(context.Context, *Tree) error {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.reconciled++
		return nil
	}}
}

func (c *counting) seen() ([]string, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.ran), c.reconciled
}

// eventLine is a line of `incus monitor --format=json` of the action on the instance.
func eventLine(action, name string) string {
	return fmt.Sprintf(`{"type":"lifecycle","timestamp":"2026-12-05T10:00:00Z","metadata":{"action":%q,"source":"/1.0/instances/%s","requestor":{}},"project":"default"}`, action, name)
}

// familyAt is the family's list, with a-1 at the status.
func familyAt(t *testing.T, status string) effecttest.Result {
	return effecttest.Result{Out: incusList(t,
		held{name: "a", id: 900001}, held{name: "b", id: 900002},
		held{name: "a-1", id: 900003, parent: "a", label: "first", status: status},
		held{name: "a-2", id: 900004, parent: "a", status: "Stopped"},
		held{name: "a-1-1", id: 900005, parent: "a-1"}, held{name: "b-1", id: 900006, parent: "b"})}
}

// eventHost is a service over the family's instances whose one part counts its hooks.
func eventHost(t *testing.T) (*Service, *effecttest.Machine, *counting) {
	m := effecttest.NewMachine()
	m.Results[listCommand] = effecttest.Result{Out: family(t)}
	svc := service(t, m, &fakeListen{})
	c := &counting{}
	svc.Parts = []Part{c.part()}
	return svc, m, c
}

// A start that Incus makes alone runs the fork's Started hooks, once, and again after a stop.
func TestEventStartRunsStarted(t *testing.T) {
	t.Parallel()
	svc, m, c := eventHost(t)
	for _, ev := range []struct{ action, name, status string }{
		{"instance-started", "a-1", "Running"}, {"instance-started", "a-1", "Running"},
		{"instance-shutdown", "a-1", "Stopped"}, {"instance-stopped", "a-1", "Stopped"},
		{"instance-started", "a-1", "Running"}, {"instance-started", "a-1-1", "Running"},
	} {
		m.Results[listCommand] = familyAt(t, ev.status)
		svc.event(t.Context(), eventLine(ev.action, ev.name))
	}
	want := []string{"started a-1", "started a-1", "started a-1-1"}
	if got, _ := c.seen(); !slices.Equal(got, want) {
		t.Errorf("hooks = %q, want %q", got, want)
	}
}

// A listed guest's start runs no fork's hook, nor does an instance of another project, an action
// on no instance, or a line that is no event.
func TestEventOfAListedGuestRunsNoForkPart(t *testing.T) {
	t.Parallel()
	svc, _, c := eventHost(t)
	for _, line := range []string{
		eventLine("instance-started", "a"),
		strings.Replace(eventLine("instance-started", "a-1"), `"project":"default"`, `"project":"other"`, 1),
		strings.Replace(eventLine("instance-started", "a-1"), "/1.0/instances/a-1", "/1.0/instances/a-1?project=other", 1),
		eventLine("instance-started", "../a-1"),
		eventLine("instance-created", "a-1"),
		`{"type":"logging","metadata":{"message":"instance-started"}}`,
		"", "not json",
	} {
		svc.event(t.Context(), line)
	}
	if got, _ := c.seen(); len(got) != 0 {
		t.Errorf("hooks = %q, want none", got)
	}
}

// The event of the service's own start runs no hook a second time. After a stop, whoever made it, a
// start that Incus makes alone runs Started.
func TestEventOfAnOwnStartRunsNoSecondStarted(t *testing.T) {
	t.Parallel()
	svc, m, c := eventHost(t)
	m.Results["incus start a-1"] = effecttest.Result{}
	m.Results["incus exec a-1 -- sh -c "+incusrole.ReadyScript] = effecttest.Result{}
	m.Results["incus stop --timeout 30 a-1"] = effecttest.Result{}
	f := Fork{Name: "a-1", ID: 900003, Parent: "a"}
	if err := svc.Start(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	svc.event(t.Context(), eventLine("instance-started", "a-1"))
	m.Results[listCommand] = familyAt(t, "Stopped")
	svc.event(t.Context(), eventLine("instance-stopped", "a-1"))
	m.Results[listCommand] = familyAt(t, "Running")
	svc.event(t.Context(), eventLine("instance-started", "a-1"))
	if err := svc.Stop(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	svc.event(t.Context(), eventLine("instance-started", "a-1"))
	want := []string{"started a-1", "started a-1", "started a-1"}
	if got, _ := c.seen(); !slices.Equal(got, want) {
		t.Errorf("hooks = %q, want %q", got, want)
	}
}

// An event that Incus's list no longer bears out runs no hook. So a stop's event, read after the
// next start, runs none, nor a start's, read after the next stop.
func TestAStaleEventRunsNoHook(t *testing.T) {
	t.Parallel()
	svc, m, c := eventHost(t)
	m.Results["incus start a-1"] = effecttest.Result{}
	m.Results["incus exec a-1 -- sh -c "+incusrole.ReadyScript] = effecttest.Result{}
	m.Results["incus stop --timeout 30 a-1"] = effecttest.Result{}
	f := Fork{Name: "a-1", ID: 900003, Parent: "a"}
	if err := svc.Start(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	svc.event(t.Context(), eventLine("instance-stopped", "a-1"))
	m.Results[listCommand] = familyAt(t, "Stopped")
	if err := svc.Stop(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	svc.event(t.Context(), eventLine("instance-started", "a-1"))
	if got, _ := c.seen(); !slices.Equal(got, []string{"started a-1"}) {
		t.Errorf("hooks = %q, want the service's own alone", got)
	}
}

// A fork that the service started and that someone deleted outside may have run still, so the parts
// reconcile at its delete's event. One that the service stopped first leaves them nothing.
func TestTheDeleteOfARunningForkReconciles(t *testing.T) {
	t.Parallel()
	for up, want := range map[bool]int{true: 1, false: 0} {
		svc, _, c := eventHost(t)
		var ok error
		svc.events.begin("a-1", up)
		svc.events.end("a-1", &ok)
		svc.event(t.Context(), eventLine("instance-deleted", "a-1"))
		svc.wg.Wait()
		if _, n := c.seen(); n != want {
			t.Errorf("up %t: reconciled %d times, want %d", up, n, want)
		}
	}
}

// An event of a fork that the service is starting runs no hook beside the start's.
func TestAnEventDuringTheServicesStartRunsNoHook(t *testing.T) {
	t.Parallel()
	svc, m, c := eventHost(t)
	m.Results[listCommand] = familyAt(t, "Stopped")
	m.Results["incus start a-1"] = effecttest.Result{}
	m.Results["incus exec a-1 -- sh -c "+incusrole.ReadyScript] = effecttest.Result{}
	svc.Parts[0].Starting = func(ctx context.Context, _ Fork) error {
		svc.event(ctx, eventLine("instance-stopped", "a-1"))
		return nil
	}
	if err := svc.Start(t.Context(), Fork{Name: "a-1", ID: 900003, Parent: "a"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.seen(); !slices.Equal(got, []string{"started a-1"}) {
		t.Errorf("hooks = %q, want the start's Started alone", got)
	}
}

// A failed start leaves the fork's state unknown, so Incus's event of it runs Started.
func TestEventAfterAFailedStartRunsStarted(t *testing.T) {
	t.Parallel()
	svc, m, c := eventHost(t)
	m.Results["incus start a-1"] = effecttest.Result{}
	m.Results["incus exec a-1 -- sh -c "+incusrole.ReadyScript] = effecttest.Result{Err: fmt.Errorf("exit status 1")}
	if err := svc.Start(t.Context(), Fork{Name: "a-1", ID: 900003, Parent: "a"}); err == nil {
		t.Fatal("the start passed with no boot")
	}
	svc.event(t.Context(), eventLine("instance-started", "a-1"))
	if got, _ := c.seen(); !slices.Equal(got, []string{"started a-1"}) {
		t.Errorf("hooks = %q, want Started once, from the event", got)
	}
}

// The stream starts again after it ends, and the parts reconcile each time, as an event may have
// passed while the stream was down. Its events run their hooks, even of a fork that the service
// started last, as a stop may have passed too.
func TestEventStreamRestartsAndReconciles(t *testing.T) {
	t.Parallel()
	svc, m, c := eventHost(t)
	var ok error
	svc.events.begin("a-1", true)
	svc.events.end("a-1", &ok)
	// No stream settles, so each reconciles once: the third reconcile is the third stream's.
	svc.events.first, svc.events.most, svc.events.settle = time.Millisecond, 4*time.Millisecond, time.Minute
	m.Results["incus monitor --type=lifecycle --format=json"] = effecttest.Result{Out: []byte(eventLine("instance-started", "a-1") + "\n\n")}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.follow(ctx)
	}()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if _, n := c.seen(); n >= 3 {
			break
		}
	}
	cancel()
	<-done
	svc.wg.Wait()
	ran, reconciled := c.seen()
	if reconciled < 3 || len(ran) == 0 || slices.ContainsFunc(ran, func(r string) bool { return r != "started a-1" }) {
		t.Errorf("reconciled %d times, hooks %q; want 3 or more, and Started alone", reconciled, ran)
	}
	if streams := len(slices.DeleteFunc(slices.Clone(m.Calls), func(c string) bool { return !strings.Contains(c, "incus monitor") })); streams < 3 {
		t.Errorf("the stream ran %d times, want 3 or more", streams)
	}
}

// The service follows Incus's events once it runs: the parts reconcile as the stream starts.
func TestRunFollowsIncusEvents(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a")
	c := &counting{}
	h.svc.Parts = []Part{c.part()}
	h.svc.events.off = false
	h.svc.events.first, h.svc.events.most, h.svc.events.settle = time.Millisecond, 4*time.Millisecond, time.Millisecond
	h.run(t)
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if _, n := c.seen(); n > 0 {
			return
		}
	}
	t.Error("the parts did not reconcile in 5 s, so the service follows no event")
}

// late is a stream that connects after its delay, reads one line, and runs until ctx ends.
type late struct {
	*effecttest.Machine
	delay time.Duration
}

func (l late) PassLines(ctx context.Context, _ []byte, take func(string) bool, _ string, _ ...string) error {
	select {
	case <-time.After(l.delay):
		take(eventLine("instance-updated", "a-1"))
	case <-ctx.Done():
	}
	<-ctx.Done()
	return ctx.Err()
}

// A stream that connects past the settle missed what passed between the reconcile's list and its
// connection, so the parts reconcile again at its first line.
func TestEventStreamReconcilesAtItsFirstLine(t *testing.T) {
	t.Parallel()
	svc, m, c := eventHost(t)
	svc.M = late{Machine: m, delay: 200 * time.Millisecond}
	svc.events.first, svc.events.most, svc.events.settle = time.Second, time.Minute, time.Millisecond
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.follow(ctx)
	}()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if _, n := c.seen(); n >= 2 {
			break
		}
	}
	cancel()
	<-done
	svc.wg.Wait()
	if _, n := c.seen(); n != 2 {
		t.Errorf("reconciled %d times, want 2: at the settle and at the first line", n)
	}
}
