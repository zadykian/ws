package daemon

import "sync"

// keyedLock is a lock by name, a fork's or a parent's. A name's entry goes with the last caller
// that holds or waits on it, not with the fork's removal, as a caller may wait on it then.
type keyedLock struct {
	mu    sync.Mutex
	names map[string]*nameLock
}

// nameLock is one name's lock, with the count of the callers that hold it or wait on it.
type nameLock struct {
	sync.Mutex
	refs int
}

// Lock takes the name's lock, and returns its unlock.
func (k *keyedLock) Lock(name string) (unlock func()) {
	k.mu.Lock()
	if k.names == nil {
		k.names = map[string]*nameLock{}
	}
	l := k.names[name]
	if l == nil {
		l = &nameLock{}
		k.names[name] = l
	}
	l.refs++
	k.mu.Unlock()
	l.Lock()
	return func() {
		l.Unlock()
		k.mu.Lock()
		defer k.mu.Unlock()
		if l.refs--; l.refs == 0 {
			delete(k.names, name)
		}
	}
}
