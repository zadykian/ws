package daemon

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// Semaphores are the counts of WS_FORKS_SEMAPHORES, with each name's holders and its line of
// waiters, for every caller of the host. A slot goes to the first in line, and a caller that holds
// a name and asks again waits behind itself.
type Semaphores struct {
	Now func() time.Time

	mu     sync.Mutex
	byName map[string]*semaphore
}

// semaphore is one name. A name that a reload dropped keeps its holders until they end, and takes
// no new caller.
type semaphore struct {
	count   int
	dropped bool
	holders []*Lease
	waiters []*Lease
	// changed is closed and made anew at each change of the name, which wakes its waiters alone to
	// look again: a waiter's place moves with its own name only.
	changed chan struct{}
}

// Lease is a caller's place at a semaphore: in its line first, then a slot.
type Lease struct {
	sems   *Semaphores
	name   string
	caller string
	since  time.Time
	// held is a slot taken, refused a name dropped while the lease waited, and done a lease that
	// left. Each is under the semaphores' mu.
	held, refused, done bool
	// queued is the lease's place in the line at its Enter, empty where Enter granted it a slot.
	// Enter sets it before it returns the lease, and nothing changes it after.
	queued string
}

// newSemaphores returns semaphores with no name, which SetCounts gives them.
func newSemaphores(now func() time.Time) *Semaphores {
	return &Semaphores{Now: now, byName: map[string]*semaphore{}}
}

// errSemUnknown is the fail of a name that WS_FORKS_SEMAPHORES lacks: the command does not run, so
// that a name mistyped never runs past every count.
func errSemUnknown(name string) error {
	return fail("sem-unknown", wire.ExitSoftware, "WS_FORKS_SEMAPHORES names no semaphore %q, so the command did not run", name)
}

// SetCounts takes the counts of a read of WS_FORKS_SEMAPHORES, for the leases taken after it. A
// lowered count keeps its holders and grants no slot until they fall below it. A name that counts
// lacks keeps its holders, and its waiters fail as for a name unknown.
func (s *Semaphores) SetCounts(counts map[string]int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for name, sem := range s.byName {
		if _, ok := counts[name]; ok {
			continue
		}
		sem.dropped = true
		for _, w := range sem.waiters {
			w.refused, w.done = true, true
		}
		sem.waiters = nil
		sem.wake()
		if len(sem.holders) == 0 {
			delete(s.byName, name)
		}
	}
	for name, n := range counts {
		sem := s.byName[name]
		if sem == nil {
			sem = &semaphore{changed: make(chan struct{})}
			s.byName[name] = sem
		}
		sem.count, sem.dropped = n, false
		s.grant(sem)
		sem.wake()
	}
}

// Enter puts caller in the line of name, and grants it a slot where one is free.
func (s *Semaphores) Enter(name, caller string) (*Lease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sem := s.byName[name]
	if sem == nil || sem.dropped {
		return nil, errSemUnknown(name)
	}
	l := &Lease{sems: s, name: name, caller: caller, since: s.Now()}
	sem.waiters = append(sem.waiters, l)
	s.grant(sem)
	if !l.held {
		l.queued = s.place(l)
	}
	sem.wake()
	return l, nil
}

// Wait returns once the lease holds a slot, or ctx ends. A lease that Enter put in the line notes
// its place there first, though a release before Wait may have granted it the slot: its caller
// learns that it waited. Each time its place changes after, note gets a line that names the
// holders and the waiters ahead.
func (s *Semaphores) Wait(ctx context.Context, l *Lease, note func(line string)) error {
	last := l.queued
	if last != "" {
		note(last)
	}
	for {
		s.mu.Lock()
		held, refused := l.held, l.refused
		var line string
		var changed chan struct{}
		if !held && !refused {
			line, changed = s.place(l), s.byName[l.name].changed
		}
		s.mu.Unlock()
		switch {
		case held:
			return nil
		case refused:
			return errSemUnknown(l.name)
		}
		if line != last {
			note(line)
			last = line
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// Release frees the lease's slot, or its place in the line. A second call does nothing.
func (l *Lease) Release() {
	s := l.sems
	s.mu.Lock()
	defer s.mu.Unlock()
	if l.done {
		return
	}
	l.done = true
	sem := s.byName[l.name]
	sem.holders = slices.DeleteFunc(sem.holders, func(o *Lease) bool { return o == l })
	sem.waiters = slices.DeleteFunc(sem.waiters, func(o *Lease) bool { return o == l })
	if sem.dropped && len(sem.holders) == 0 {
		delete(s.byName, l.name)
	}
	s.grant(sem)
	sem.wake()
}

// List returns each name of WS_FORKS_SEMAPHORES, by name, with its holders and its waiters. A name
// that a reload dropped is not listed, though its holders run on.
func (s *Semaphores) List() []wire.Semaphore {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []wire.Semaphore{}
	for _, name := range slices.Sorted(maps.Keys(s.byName)) {
		sem := s.byName[name]
		if sem.dropped {
			continue
		}
		out = append(out, wire.Semaphore{Name: name, Count: sem.count, Holders: holdersOf(sem.holders), Waiters: holdersOf(sem.waiters)})
	}
	return out
}

// grant gives free slots to the first in line. Its caller holds mu.
func (s *Semaphores) grant(sem *semaphore) {
	for !sem.dropped && len(sem.holders) < sem.count && len(sem.waiters) > 0 {
		l := sem.waiters[0]
		sem.waiters = sem.waiters[1:]
		l.held, l.since = true, s.Now()
		sem.holders = append(sem.holders, l)
	}
}

// wake tells the name's waiters that it changed. Its caller holds mu.
func (sem *semaphore) wake() {
	close(sem.changed)
	sem.changed = make(chan struct{})
}

// place says what a waiter waits for, as its note shows it. Its caller holds mu.
func (s *Semaphores) place(l *Lease) string {
	sem := s.byName[l.name]
	names := make([]string, 0, len(sem.holders))
	for _, h := range sem.holders {
		names = append(names, h.caller)
	}
	line := fmt.Sprintf("waiting for %s: held by %s", l.name, strings.Join(names, ", "))
	if ahead := slices.Index(sem.waiters, l); ahead > 0 {
		line += fmt.Sprintf("; %d ahead", ahead)
	}
	return line
}

func holdersOf(leases []*Lease) []wire.Holder {
	out := []wire.Holder{}
	for _, l := range leases {
		out = append(out, wire.Holder{Caller: l.caller, Since: l.since})
	}
	return out
}
