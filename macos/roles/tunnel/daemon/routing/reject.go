package routing

import (
	"context"
	"net/netip"
	"slices"

	"github.com/zadykian/ws/engine/core/effect"
)

// reject adds a -reject route at y. One that stands there already, the other owner's or one
// that the daemon left before, stays, and the daemon takes it as its own. Where it fails, it tells
// whether another route of y's own stands, which the networks under y then follow.
func (r *runner) reject(y netip.Prefix) bool {
	if r.route("add", y, "127.0.0.1", "-reject") {
		r.own(y)
		return true
	}
	if a, ok := r.get(y); ok && a.route == y {
		r.log("cannot add a -reject route to %s, as another route stands there: the networks under it follow it", y)
		return true
	}
	r.ran.NoReject = append(r.ran.NoReject, y)
	r.log("cannot add a -reject route to %s, so it keeps the routes under it, and tries again", y)
	return false
}

// putBack adds n's route into the utun again, after its delete, where no reject took its place.
func (r *runner) putBack(n netip.Prefix) {
	if !r.route("add", n, "-interface", r.tun) {
		r.log("cannot put the route to %s back, so it may go in clear", n)
		return
	}
	r.ran.Kept = append(r.ran.Kept, n)
}

// replace takes a -reject route that stands at n, whoever added it, for n's route into the utun.
// Where that add fails, it puts the reject back, as n would go in clear. Where it does not route
// n, it tells whether another route of n's own takes n, as another server's daemon may.
func (r *runner) replace(n netip.Prefix) (routed, taken bool) {
	a, ok := r.get(n)
	if !ok || a.route != n || !a.reject {
		return false, ok && a.route == n
	}
	if !r.route("delete", n) {
		return false, false
	}
	r.disown(n)
	if r.route("add", n, "-interface", r.tun) {
		return true, false
	}
	if r.route("add", n, "127.0.0.1", "-reject") {
		r.own(n)
	} else {
		r.log("cannot put the -reject route to %s back, so it may go in clear", n)
	}
	return false, false
}

// Standing returns the networks of nets at which a -reject route of their own stands.
func Standing(ctx context.Context, m effect.Machine, nets []netip.Prefix) []netip.Prefix {
	r := runner{ctx: ctx, m: m}
	var held []netip.Prefix
	for _, n := range nets {
		if a, ok := r.get(n); ok && a.route == n && a.reject {
			held = append(held, n)
		}
	}
	return held
}

func (r *runner) own(y netip.Prefix) {
	if !slices.Contains(r.ran.Rejects, y) {
		r.ran.Rejects = append(r.ran.Rejects, y)
	}
}

func (r *runner) disown(y netip.Prefix) {
	r.ran.Rejects = slices.DeleteFunc(r.ran.Rejects, func(p netip.Prefix) bool { return p == y })
}
