// Package daemon is the fork service of the host: ws ubuntu host forks serve. It answers each
// guest on the socket that the guest's own directory holds, and names the caller by that socket,
// never by the request.
package daemon

import (
	"net/netip"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// Limits are the service's bounds, which ws ubuntu host forks reload reads again. The daemon never
// imports the values: the command turns WS_FORKS, WS_FORKS_SEMAPHORES and WS_REVIEW into these.
type Limits struct {
	// Running and Total are the most forks that run at once and that exist, Depth the most levels of
	// forks below a listed guest. A Running of 0 refuses each new fork.
	Running, Total, Depth int
	// Idle is how long a fork with no command may run, and Keep how long a stopped one stays.
	Idle, Keep time.Duration
	// Bridge is the bridge's address with its prefix, whose subnet the forks take addresses of, and
	// Reserved the listed guests' addresses, which no fork takes.
	Bridge   netip.Prefix
	Reserved []netip.Addr
	// Semaphores is each semaphore's count, which holds for the leases taken after a read.
	Semaphores map[string]int
	// Review is the reviewer guest's, which takes the rounds of the review operation.
	Review Review
}

// Review is the guest of WS_REVIEW, empty for none, and the rounds that run at once, which the
// rest wait for in line.
type Review struct {
	Guest    string
	Parallel int
}

// Wire returns the limits as reload shows them, the addresses too, so that its check sees a change
// of the bridge or of a guest's address.
func (l Limits) Wire() wire.Limits {
	w := wire.Limits{Running: l.Running, Total: l.Total, Depth: l.Depth,
		IdleSeconds: int(l.Idle / time.Second), KeepSeconds: int(l.Keep / time.Second), Bridge: l.Bridge.String(),
		Semaphores: l.Semaphores, ReviewGuest: l.Review.Guest, ReviewParallel: l.Review.Parallel}
	for _, a := range l.Reserved {
		w.Reserved = append(w.Reserved, a.String())
	}
	return w
}
