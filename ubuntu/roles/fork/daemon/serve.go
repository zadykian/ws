package daemon

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// RootSocket is the host's own socket, which ws ubuntu host forks reaches the service by.
const RootSocket = "/run/ws/forks-root.sock"

// The bounds of a connection and of the service.
const (
	// firstFrameWait is how long a connection has to send its request.
	firstFrameWait = 10 * time.Second
	// writeWait is how long a reply has to be taken, so that a client that reads nothing frees its slot.
	writeWait = 30 * time.Second
	// perListener and perService bound the open connections of one guest's subtree, and of all.
	perListener = 64
	perService  = 1024
	// treeTTL is how long the tree stays, as a burst of calls would each list the instances.
	treeTTL = 2 * time.Second
	// acceptBackoff is the pause after an accept that failed and left its listener open.
	acceptBackoff = 100 * time.Millisecond
)

// Service answers the guests of one host. It names each caller by the listener that took the
// connection. A test sets the fields that New leaves at their defaults.
type Service struct {
	M effect.Machine
	// Listen opens a socket. Load reads the limits, from the host's values.
	Listen ListenFunc
	Load   func(ctx context.Context) (Limits, error)
	// Log takes a line for the journal. It never gets a request's body.
	Log func(line string)
	// Present reports whether a listener's socket is still on disk, which a guest's removal ends.
	Present func(path string) bool
	// Ready is called once the service listens for each guest that it can, as systemd's notify
	// type waits for. A test leaves it empty.
	Ready func()
	// Dir holds a directory a guest, and RootSocket is the host's own socket.
	Dir        string
	RootSocket string
	// FirstFrame is how long a request may take, and WriteWait how long a client has to take each
	// frame. PerListener bounds the connections of a subtree, and PerService those of every guest.
	FirstFrame  time.Duration
	WriteWait   time.Duration
	PerListener int
	PerService  int
	// Parts are the lifecycle's shares of a fork.
	Parts []Part
	// Clean reports that a fork holds no work that its removal would lose, and Busy that it runs a
	// command, which New sets. Where one is unset, no fork is clean, or none is busy. Now gives a
	// fork's birth.
	Clean, Busy func(context.Context, Node) (bool, error)
	Now         func() time.Time

	ops      []Operation
	sems     *Semaphores
	reader   *Reader
	creating creates
	execs    execs
	events   follow

	// addrMu holds a pick of an address until Incus holds it.
	addrMu sync.Mutex
	// idle holds when each fork that runs last ran a command, which the idle sweep reads.
	idle idleClock

	mu       sync.Mutex
	limits   Limits
	attached map[string]*attachment
	root     *attachment
	base     context.Context
	stopped  bool
	total    chan struct{}
	wg       sync.WaitGroup

	// life keeps a reload's read and its change of the listeners apart from a fork's listen and
	// drop. A stale read so neither closes nor opens a fork's listener.
	life sync.RWMutex
}

// New returns the service of the host that m runs on.
func New(m effect.Machine, listen ListenFunc, load func(context.Context) (Limits, error)) *Service {
	s := &Service{
		M: m, Listen: listen, Load: load, Log: func(string) {}, Dir: handles.GuestsDir, RootSocket: RootSocket, ops: operations(),
		sems:       newSemaphores(time.Now),
		FirstFrame: firstFrameWait, WriteWait: writeWait, Present: present, PerListener: perListener, PerService: perService,
	}
	s.Parts = parts(s)
	s.Now = time.Now
	s.Busy = s.busy
	s.Clean = s.clean
	return s
}

// Limits returns the bounds that the service holds.
func (s *Service) Limits() Limits {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.limits
}

// Run serves until ctx ends, then closes each listener, which removes its socket, and each
// connection. It reads the limits and the instances first, and listens on the host's own socket and
// on each guest's.
func (s *Service) Run(ctx context.Context) error {
	reconciles := slices.ContainsFunc(s.Parts, func(p Part) bool { return p.Reconcile != nil })
	limits, err := s.Load(ctx)
	if err != nil {
		return err
	}
	ln, err := s.Listen(s.RootSocket, rootSocketMode)
	if err != nil {
		return err
	}
	// Each write is under mu, as a reload or Limits may read the state while the service starts.
	s.mu.Lock()
	s.reader = &Reader{M: s.M, Now: time.Now, TTL: treeTTL}
	s.attached = map[string]*attachment{}
	s.total = make(chan struct{}, s.PerService)
	s.base = ctx
	s.limits = limits
	s.root = &attachment{ln: ln, slots: make(chan struct{}, s.PerListener)}
	s.mu.Unlock()
	s.sems.SetCounts(limits.Semaphores)
	s.wg.Go(func() { s.accept(s.root, Caller{Root: true}) })
	tree, err := s.mend(ctx)
	if err != nil {
		s.stop()
		return err
	}
	s.reconcile(tree, true)
	if !s.events.off {
		s.wg.Go(func() { s.follow(ctx) })
	}
	if s.Ready != nil {
		s.Ready()
	}
	// A host run that brings a new ws restarts the service, so its start reconciles the forks. The
	// follower does so as its stream begins, and the start does where a test keeps the follower off.
	if reconciles && s.events.off {
		s.wg.Go(func() { s.reconcileParts(ctx) })
	}
	s.wg.Go(func() { s.watchIdle(ctx) })
	<-ctx.Done()
	s.stop()
	return nil
}

// stop closes every listener and waits for every connection to end.
func (s *Service) stop() {
	s.mu.Lock()
	s.stopped = true
	for name := range s.attached {
		s.detach(name)
	}
	_ = s.root.ln.Close()
	s.mu.Unlock()
	s.wg.Wait()
}

// Reload reads the limits again, unless check is set, and attaches each guest that has a directory
// and no listener. It returns the limits, the listeners held, and the names that lack one.
func (s *Service) Reload(ctx context.Context, check bool) (wire.ReloadReply, error) {
	if !check {
		limits, err := s.Load(ctx)
		if err != nil {
			return wire.ReloadReply{}, fmt.Errorf("the limits do not read: %w", err)
		}
		s.mu.Lock()
		s.limits = limits
		s.sems.SetCounts(limits.Semaphores)
		s.mu.Unlock()
	}
	s.life.Lock()
	s.reader.Invalidate()
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		s.life.Unlock()
		return wire.ReloadReply{}, err
	}
	missing := s.reconcile(tree, !check)
	s.life.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	// The pushes outlive the reply, as a fork whose commands hang would hold each reload, and so a
	// guest's removal, for their bound.
	if base := s.base; !check && !s.stopped {
		s.wg.Go(func() { s.reconcileParts(base) })
	}
	return wire.ReloadReply{Limits: s.limits.Wire(), Listeners: s.attachedNames(), Missing: missing}, nil
}

// accept takes the connections of one listener, as caller, until the listener closes. A listener
// shares PerListener connections with its subtree, and the guests PerService: a connection past
// either is closed.
func (s *Service) accept(a *attachment, caller Caller) {
	for {
		conn, err := a.ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			s.Log(fmt.Sprintf("fork: accept: %v", err))
			select {
			case <-time.After(acceptBackoff):
				continue
			case <-s.base.Done():
				return
			}
		}
		if !s.reserve(a) {
			_ = conn.Close()
			continue
		}
		s.wg.Go(func() {
			defer s.release(a)
			s.handle(conn, caller)
		})
	}
}

// reserve takes a slot of the listener and of the service, or none. Root's socket takes none of
// the service's, so that the guests' connections leave root its own.
func (s *Service) reserve(a *attachment) bool {
	select {
	case a.slots <- struct{}{}:
	default:
		return false
	}
	if a == s.root {
		return true
	}
	select {
	case s.total <- struct{}{}:
		return true
	default:
		<-a.slots
		return false
	}
}

// release gives back what reserve took.
func (s *Service) release(a *attachment) {
	<-a.slots
	if a != s.root {
		<-s.total
	}
}

// label names a caller for the journal.
func (c Caller) label() string {
	if c.Root {
		return "root"
	}
	return c.Name
}
