package daemon

import (
	"fmt"
	"sync"
)

// forkLock returns the lock of the fork's record, so that two execs lose neither's directory.
func (e *execs) forkLock(fork string) *sync.Mutex {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.locks == nil {
		e.locks = map[string]*sync.Mutex{}
	}
	if e.locks[fork] == nil {
		e.locks[fork] = &sync.Mutex{}
	}
	return e.locks[fork]
}

// ready records dir as the fork's, under the fork's lock.
func (s *Service) ready(c *Call, name, dir string) error {
	lock := s.execs.forkLock(name)
	lock.Lock()
	defer lock.Unlock()
	if err := s.recordDir(c.Ctx, name, dir); err != nil {
		return fmt.Errorf("record the directory of %s: %w", name, err)
	}
	return nil
}
