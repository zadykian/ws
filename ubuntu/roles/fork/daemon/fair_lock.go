package daemon

// fairLock is a lock that goes to those that wait in the order in which they came. A sync.Mutex may
// go back to the caller that freed it a moment ago, before a woken waiter takes it.
type fairLock chan struct{}

func newFairLock() fairLock { return make(fairLock, 1) }

func (l fairLock) Lock() { l <- struct{}{} }

func (l fairLock) Unlock() { <-l }
