// Package routetest holds a Mac's routing table for the tests of the tunnel's daemon. It answers
// route as a Mac does: an add or a delete exits 0 even where it fails, and route -n get shows what
// stands. So a test scripts no answer that a Mac never gives.
package routetest

import (
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// Route is a route of the table, to a network other than the default.
type Route struct {
	Net    netip.Prefix
	Iface  string
	Reject bool
	// Masked gives a /32's answer a mask line. A host route's answer holds none by default.
	Masked bool
}

// Into is the route to n through the interface.
func Into(n netip.Prefix, iface string) Route { return Route{Net: n, Iface: iface} }

// Reject is a -reject route to 127.0.0.1 at n, which goes through lo0.
func Reject(n netip.Prefix) Route { return Route{Net: n, Iface: "lo0", Reject: true} }

// Table is a Mac's routing table, with a default route through en0 beside its routes.
type Table struct {
	routes []Route
}

// New returns a table that holds the routes.
func New(routes ...Route) *Table { return &Table{routes: slices.Clone(routes)} }

// At says what stands at the network n itself: the interface of its route, "reject" for a
// -reject route, or "none".
func (t *Table) At(n netip.Prefix) string {
	i := t.index(n)
	switch {
	case i < 0:
		return "none"
	case t.routes[i].Reject:
		return "reject"
	}
	return t.routes[i].Iface
}

// Answer runs a command of route as a Mac would, and returns false for any other command. An add
// over a route that stands at its network, or a delete of none, changes nothing and exits 0.
// A form of route that the table does not know fails, so that a test does not miss it.
func (t *Table) Answer(name string, args []string) (effecttest.Result, bool) {
	if name != "route" {
		return effecttest.Result{}, false
	}
	for len(args) > 0 && (args[0] == "-q" || args[0] == "-n") {
		args = args[1:]
	}
	if len(args) < 3 || args[1] != "-inet" {
		return unknown(args), true
	}
	n, err := netip.ParsePrefix(args[2])
	if err != nil {
		return unknown(args), true
	}
	verb, rest := args[0], args[3:]
	switch {
	case verb == "get" && len(rest) == 0:
		return effecttest.Result{Out: []byte(t.get(n))}, true
	case verb == "delete" && len(rest) == 0:
		if i := t.index(n); i >= 0 {
			t.routes = slices.Delete(t.routes, i, i+1)
		}
	case verb == "add" && len(rest) == 2 && rest[0] == "-interface":
		t.add(Into(n, rest[1]))
	case verb == "add" && slices.Equal(rest, []string{"127.0.0.1", "-reject"}):
		t.add(Reject(n))
	default:
		return unknown(args), true
	}
	return effecttest.Result{}, true
}

func unknown(args []string) effecttest.Result {
	return effecttest.Result{Err: fmt.Errorf("routetest: no model of route %s", strings.Join(args, " "))}
}

func (t *Table) add(r Route) {
	if t.index(r.Net) < 0 {
		t.routes = append(t.routes, r)
	}
}

func (t *Table) index(n netip.Prefix) int {
	return slices.IndexFunc(t.routes, func(r Route) bool { return r.Net == n })
}

// get is route -n get's answer for n, in a Mac's words. A lookup with a mask, the one form the
// daemon runs, answers n's own route, else the default, as CI's macOS runner showed. That no wider
// route answers in its place is read from xnu's sources, not from a run.
func (t *Table) get(n netip.Prefix) string {
	to := "   route to: " + n.Addr().String() + "\n"
	i := t.index(n)
	if i < 0 {
		return to + "destination: default\n       mask: default\n    gateway: 192.168.1.1\n" +
			"  interface: en0\n      flags: <UP,GATEWAY,DONE,STATIC,PRCLONING>\n"
	}
	r := t.routes[i]
	out := to + "destination: " + r.Net.Addr().String() + "\n"
	if r.Net.Bits() < 32 || r.Masked {
		out += "       mask: " + net.IP(net.CIDRMask(r.Net.Bits(), 32)).String() + "\n"
	}
	switch {
	case r.Reject:
		return out + "    gateway: 127.0.0.1\n  interface: lo0\n      flags: <UP,GATEWAY,REJECT,DONE,STATIC>\n"
	case r.Net.Bits() == 32:
		return out + "  interface: " + r.Iface + "\n      flags: <UP,HOST,DONE,STATIC>\n"
	}
	return out + "  interface: " + r.Iface + "\n      flags: <UP,DONE,STATIC,PRCLONING>\n"
}
