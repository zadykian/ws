package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
)

// The pauses of the stream of Incus's events. Each end doubles the pause up to the most, and a
// stream that ran the most starts it again at the first. settle is how long a stream that reads no
// line runs before the parts reconcile, which mends what it missed as it began.
const (
	followFirst  = time.Second
	followMost   = time.Minute
	followSettle = 2 * time.Second
)

// follow is what the service brought each fork to, a start or a stop, so that Incus's event of the
// service's own runs no hook twice. doing counts its starts and stops in flight, and held an
// event's hooks in flight, so that neither runs beside the other. Its pauses are the consts'.
type follow struct {
	mu                  sync.Mutex
	own                 map[string]bool
	doing               map[string]int
	held                map[string]chan struct{}
	first, most, settle time.Duration
	// off keeps Run from following Incus's events. A test sets it, whose machine plays no stream
	// and which changes its machine while the service runs.
	off bool
}

// fill makes the maps, which a zero follow lacks. The caller holds mu.
func (e *follow) fill() {
	if e.own == nil {
		e.own, e.doing, e.held = map[string]bool{}, map[string]int{}, map[string]chan struct{}{}
	}
}

// begin records that the service starts the fork, where up is set, or stops it. It waits first for
// the hooks of an event of the fork, which then saw the fork as Incus left it.
func (e *follow) begin(name string, up bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.fill()
	for e.held[name] != nil {
		wait := e.held[name]
		e.mu.Unlock()
		<-wait
		e.mu.Lock()
	}
	e.own[name] = up
	e.doing[name]++
}

// end records that the start or stop is over. A failure drops what begin recorded, as the fork's
// state is then unknown, and the next event's hooks run.
func (e *follow) end(name string, err *error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.doing[name]--; e.doing[name] <= 0 {
		delete(e.doing, name)
	}
	if *err != nil {
		delete(e.own, name)
	}
}

// hold marks an event's hooks of the fork as in flight, and returns their release. It fails while
// the service starts or stops the fork, as the event is then that start's or stop's, or older.
func (e *follow) hold(name string) (func(), bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.fill()
	if e.doing[name] > 0 || e.held[name] != nil {
		return nil, false
	}
	done := make(chan struct{})
	e.held[name] = done
	return func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		delete(e.held, name)
		close(done)
	}, true
}

// forget drops what the service did last to the deleted fork. It reports whether the fork may have
// run still, as its stop's event then found it unlisted and ran no hook.
func (e *follow) forget(name string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	up, ok := e.own[name]
	delete(e.own, name)
	return up || !ok
}

// reset forgets what the service did last to each fork with no start or stop in flight. A stream
// that begins may have missed an event, so the next event's hooks run.
func (e *follow) reset() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for name := range e.own {
		if e.doing[name] == 0 {
			delete(e.own, name)
		}
	}
}

// take records an event that brought the fork up or down, and reports whether its hooks are due:
// they are not where the service brought it so itself.
func (e *follow) take(name string, up bool) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if was, ok := e.own[name]; ok && was == up {
		return false
	}
	if e.own == nil {
		e.own = map[string]bool{}
	}
	e.own[name] = up
	return true
}

// starting reports whether a start of the service's is in flight for the fork.
func (e *follow) starting(name string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.doing[name] > 0 && e.own[name]
}

// pauses returns the first and the most pause, and the settle.
func (e *follow) pauses() (first, most, settle time.Duration) {
	first, most, settle = e.first, e.most, e.settle
	if first == 0 {
		first, most, settle = followFirst, followMost, followSettle
	}
	return first, most, settle
}

// follow reads Incus's lifecycle events until ctx ends. A fork that Incus started or stopped
// alone, as at the host's boot, runs the parts' Started or Stopped hooks. Each time the stream
// starts, the parts reconcile, as an event may have passed while the stream was down.
func (s *Service) follow(ctx context.Context) {
	lines, ok := s.M.(effect.Lines)
	if !ok {
		s.Log("fork: the machine streams no command, so no start that Incus makes runs a fork's hooks")
		return
	}
	first, most, settle := s.events.pauses()
	wait := first
	for {
		s.events.reset()
		began := time.Now()
		done, read := make(chan struct{}), make(chan struct{})
		s.wg.Go(func() { s.settled(ctx, settle, done, read) })
		unread := true
		err := lines.PassLines(ctx, nil, func(line string) bool {
			if unread {
				unread = false
				close(read)
			}
			s.event(ctx, line)
			return true
		}, "incus", "monitor", "--type=lifecycle", "--format=json")
		close(done)
		if time.Since(began) >= most {
			wait = first
		}
		s.Log(fmt.Sprintf("fork: Incus's events ended, again in %s: %v", wait, err))
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(2*wait, most)
	}
}

// settled reconciles the parts at the stream's first line, or at settle and again at the first
// line. Only a line shows that the stream connected, and a list before it may miss an event. It
// returns as the stream ends.
func (s *Service) settled(ctx context.Context, settle time.Duration, done, read <-chan struct{}) {
	select {
	case <-done:
	case <-read:
	case <-time.After(settle):
		if ctx.Err() == nil {
			s.reconcileParts(ctx)
		}
		select {
		case <-done:
			return
		case <-read:
		}
	}
	if ctx.Err() == nil {
		s.reconcileParts(ctx)
	}
}

// lifecycle is an event of `incus monitor --format=json`, a line each, as Incus's api.Event and
// api.EventLifecycle give it.
type lifecycle struct {
	Type     string `json:"type"`
	Project  string `json:"project"`
	Metadata struct {
		Action string `json:"action"`
		Source string `json:"source"`
	} `json:"metadata"`
}

// event runs the hooks of one line of the stream, and the parts' reconcile at the delete of a fork
// that may have run. A line that is no fork's start or stop of the default project runs no hook.
func (s *Service) event(ctx context.Context, line string) {
	if strings.TrimSpace(line) == "" {
		return
	}
	var ev lifecycle
	if err := json.Unmarshal([]byte(line), &ev); err != nil || ev.Type != "lifecycle" {
		return
	}
	name, ok := instanceOf(ev)
	if !ok {
		return
	}
	switch ev.Metadata.Action {
	case "instance-started":
		s.followed(ctx, name, true)
		s.instanceStarted(ctx, name)
	case "instance-stopped", "instance-shutdown":
		s.followed(ctx, name, false)
	case "instance-deleted":
		if s.events.forget(name) {
			s.reconcileParts(ctx)
		}
	}
}

// instanceOf returns the instance that the event's source names, /1.0/instances/NAME, where its
// project is the default one, which ws's instances are in.
func instanceOf(ev lifecycle) (string, bool) {
	u, err := url.Parse(ev.Metadata.Source)
	if err != nil {
		return "", false
	}
	for _, p := range []string{ev.Project, u.Query().Get("project")} {
		if p != "" && p != "default" {
			return "", false
		}
	}
	name, ok := strings.CutPrefix(u.Path, "/1.0/instances/")
	if !ok || !ValidName(name) {
		return "", false
	}
	return name, true
}

// followed runs the Started or Stopped hooks of the fork that Incus brought up or down, unless the
// service did so itself, or brings it so now. A listed guest, a fork whose create is in flight, and
// an event that Incus's list no longer bears out run none.
func (s *Service) followed(ctx context.Context, name string, up bool) {
	release, ok := s.events.hold(name)
	if !ok {
		return
	}
	defer release()
	s.reader.Invalidate()
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		s.Log(fmt.Sprintf("fork: the event of %s finds no tree: %v", name, err))
		return
	}
	n, ok := tree.Node(name)
	if !ok || !n.State.IsFork() || n.State.Born.IsZero() || (n.Status == "Running") != up || !s.events.take(name, up) {
		return
	}
	phase, h := "Started", func(p Part) func(context.Context, Fork) error { return p.Started }
	if !up {
		phase, h = "Stopped", func(p Part) func(context.Context, Fork) error { return p.Stopped }
	}
	if err := runHooks(ctx, s.Parts, h, false, nodeFork(n)); err != nil {
		s.Log(fmt.Sprintf("fork: %s, which Incus ran alone: %v", phase, err))
	}
}
