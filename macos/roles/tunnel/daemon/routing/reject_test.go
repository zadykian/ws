package routing

import (
	"context"
	"net/netip"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/tunnel/daemon/routing/routetest"
	tunnel "github.com/zadykian/ws/macos/roles/tunnel/plan"
)

var (
	corp = netip.MustParsePrefix("10.20.0.0/16")
	lab  = netip.MustParsePrefix("10.20.5.0/24")
)

// takeBack is the plan of a take-back of corp, whose reject the daemon left.
var takeBack = tunnel.RoutePlan{Want: []netip.Prefix{corp}, Add: []netip.Prefix{corp}}.WithRejects(nil, nil, []netip.Prefix{corp})

func TestRunRoutesRejectsAtAYield(t *testing.T) {
	m := newMac(routetest.Into(lab, "utun4"), routetest.Into(corp, "utun4"))
	plan := tunnel.RoutePlan{Delete: []netip.Prefix{lab, corp}}.WithRejects([]netip.Prefix{corp}, []netip.Prefix{corp}, nil)
	ran := RunRoutes(context.Background(), m, plan, "utun4", nil)
	// The reject at the network itself comes once its route is gone, as the two cannot stand at once.
	want := []string{
		"run route -n get -inet 10.20.5.0/24", "run route -q -n delete -inet 10.20.5.0/24", "run route -n get -inet 10.20.5.0/24",
		"run route -n get -inet 10.20.0.0/16", "run route -q -n delete -inet 10.20.0.0/16", "run route -n get -inet 10.20.0.0/16",
		"run route -q -n add -inet 10.20.0.0/16 127.0.0.1 -reject", "run route -n get -inet 10.20.0.0/16",
	}
	if !slices.Equal(m.Calls, want) || !slices.Equal(ran.Rejects, []netip.Prefix{corp}) || len(ran.Logs) != 0 {
		t.Errorf("calls = %q, rejects = %v, logs = %q", m.Calls, ran.Rejects, ran.Logs)
	}
	if m.routes.At(lab) != "none" || m.routes.At(corp) != "reject" {
		t.Errorf("table at lab, corp = %q, %q", m.routes.At(lab), m.routes.At(corp))
	}
}

func TestRunRoutesRejectsEachNetworkRightAfterItsDelete(t *testing.T) {
	other := netip.MustParsePrefix("172.16.0.0/12")
	m := newMac(routetest.Into(corp, "utun4"), routetest.Into(other, "utun4"))
	plan := tunnel.RoutePlan{Delete: []netip.Prefix{corp, other}}.WithRejects([]netip.Prefix{corp}, []netip.Prefix{corp}, nil)
	RunRoutes(context.Background(), m, plan, "utun4", nil)
	want := []string{
		"run route -n get -inet 10.20.0.0/16", "run route -q -n delete -inet 10.20.0.0/16", "run route -n get -inet 10.20.0.0/16",
		"run route -q -n add -inet 10.20.0.0/16 127.0.0.1 -reject", "run route -n get -inet 10.20.0.0/16",
		"run route -n get -inet 172.16.0.0/12", "run route -q -n delete -inet 172.16.0.0/12", "run route -n get -inet 172.16.0.0/12",
	}
	if !slices.Equal(m.Calls, want) {
		t.Errorf("calls = %q, want %q: no network waits through another's delete", m.Calls, want)
	}
}

func TestRunRoutesRejectsAWiderYieldFirst(t *testing.T) {
	m := newMac(routetest.Into(lab, "utun4"))
	plan := tunnel.RoutePlan{Delete: []netip.Prefix{lab}}.WithRejects([]netip.Prefix{corp}, []netip.Prefix{corp}, nil)
	RunRoutes(context.Background(), m, plan, "utun4", nil)
	if want := "run route -q -n add -inet 10.20.0.0/16 127.0.0.1 -reject"; len(m.Calls) == 0 || m.Calls[0] != want {
		t.Errorf("calls = %q, want %q first", m.Calls, want)
	}
}

func TestRunRoutesLeavesARejectThatStands(t *testing.T) {
	m := newMac(routetest.Reject(corp))
	ran := RunRoutes(context.Background(), m, tunnel.RoutePlan{Reject: []netip.Prefix{corp}}, "utun4", nil)
	// A daemon that restarts under a yield finds its own reject so, and takes it back as its own.
	if !slices.Equal(ran.Rejects, []netip.Prefix{corp}) || len(ran.Logs) != 0 || m.routes.At(corp) != "reject" {
		t.Errorf("rejects = %v, logs = %q, table = %q; want the reject that stands taken, with no log", ran.Rejects, ran.Logs, m.routes.At(corp))
	}
}

func TestRunRoutesCannotRejectOverAnotherRoute(t *testing.T) {
	m := newMac(routetest.Into(corp, "utun5"))
	ran := RunRoutes(context.Background(), m, tunnel.RoutePlan{Reject: []netip.Prefix{corp}}, "utun4", nil)
	want := []string{"cannot add a -reject route to 10.20.0.0/16, so it may go in clear until the other owner routes it"}
	if !slices.Equal(ran.Logs, want) || len(ran.Rejects) != 0 || m.routes.At(corp) != "utun5" {
		t.Errorf("logs = %q, rejects = %v, table = %q; want %q and the other route left", ran.Logs, ran.Rejects, m.routes.At(corp), want)
	}
}

func TestRunRoutesTakesBackOverAReject(t *testing.T) {
	// The reject is the other owner's here: the daemon left none.
	m := newMac(routetest.Reject(corp))
	ran := RunRoutes(context.Background(), m, tunnel.RoutePlan{Add: []netip.Prefix{corp}}, "utun4", nil)
	if len(ran.Failed) != 0 || len(ran.Rejects) != 0 || m.routes.At(corp) != "utun4" {
		t.Errorf("failed = %v, rejects = %v, table = %q, calls = %q", ran.Failed, ran.Rejects, m.routes.At(corp), m.Calls)
	}
}

func TestRunRoutesTakesBackOverItsOwnReject(t *testing.T) {
	m := newMac(routetest.Reject(corp))
	ran := RunRoutes(context.Background(), m, takeBack, "utun4", []netip.Prefix{corp})
	if len(ran.Failed) != 0 || len(ran.Rejects) != 0 || m.routes.At(corp) != "utun4" {
		t.Errorf("failed = %v, rejects = %v, table = %q; want corp routed into utun4", ran.Failed, ran.Rejects, m.routes.At(corp))
	}
	// The add fails over the reject, which gives way. The unreject then finds the route in its
	// place, and deletes nothing.
	want := []string{
		"run route -q -n add -inet 10.20.0.0/16 -interface utun4", "run route -n get -inet 10.20.0.0/16",
		"run route -n get -inet 10.20.0.0/16", "run route -q -n delete -inet 10.20.0.0/16", "run route -n get -inet 10.20.0.0/16",
		"run route -q -n add -inet 10.20.0.0/16 -interface utun4", "run route -n get -inet 10.20.0.0/16",
		"run route -n get -inet 10.20.0.0/16",
	}
	if !slices.Equal(m.Calls, want) {
		t.Errorf("calls = %q, want %q", m.Calls, want)
	}
}

func TestRunRoutesFailsAnAddOverAnotherOwnersRoute(t *testing.T) {
	// The other owner's route took the place of the daemon's reject, and stays the other owner's.
	m := newMac(routetest.Into(corp, "utun5"))
	ran := RunRoutes(context.Background(), m, takeBack, "utun4", []netip.Prefix{corp})
	if !slices.Equal(ran.Failed, []netip.Prefix{corp}) || m.routes.At(corp) != "utun5" {
		t.Errorf("failed = %v, table = %q, calls = %q; want corp failed and left", ran.Failed, m.routes.At(corp), m.Calls)
	}
	// The take-back failed, so the yield still stands for status.
	if !slices.Equal(ran.Rejects, []netip.Prefix{corp}) {
		t.Errorf("rejects = %v, want %v kept", ran.Rejects, corp)
	}
}

func TestRunRoutesPutsTheRejectBackWhereATakeBackFails(t *testing.T) {
	m := newMac(routetest.Reject(corp))
	// The add into the utun exits 0 and changes nothing, as a Mac's route does where it fails.
	m.Results["route -q -n add -inet 10.20.0.0/16 -interface utun4"] = effecttest.Result{}
	ran := RunRoutes(context.Background(), m, takeBack, "utun4", []netip.Prefix{corp})
	if !slices.Equal(ran.Failed, []netip.Prefix{corp}) || !slices.Equal(ran.Rejects, []netip.Prefix{corp}) || m.routes.At(corp) != "reject" {
		t.Errorf("failed = %v, rejects = %v, table = %q; want both %v, and the reject back", ran.Failed, ran.Rejects, m.routes.At(corp), corp)
	}
	want := []string{
		"run route -q -n add -inet 10.20.0.0/16 -interface utun4", "run route -n get -inet 10.20.0.0/16",
		"run route -n get -inet 10.20.0.0/16", "run route -q -n delete -inet 10.20.0.0/16", "run route -n get -inet 10.20.0.0/16",
		"run route -q -n add -inet 10.20.0.0/16 -interface utun4", "run route -n get -inet 10.20.0.0/16",
		"run route -q -n add -inet 10.20.0.0/16 127.0.0.1 -reject", "run route -n get -inet 10.20.0.0/16",
	}
	if !slices.Equal(m.Calls, want) {
		t.Errorf("calls = %q, want %q", m.Calls, want)
	}
}

func TestRunRoutesUnrejects(t *testing.T) {
	m := newMac(routetest.Reject(corp))
	plan := tunnel.RoutePlan{Add: []netip.Prefix{lab}}.WithRejects(nil, nil, []netip.Prefix{corp})
	ran := RunRoutes(context.Background(), m, plan, "utun4", []netip.Prefix{corp})
	want := []string{
		"run route -q -n add -inet 10.20.5.0/24 -interface utun4", "run route -n get -inet 10.20.5.0/24",
		"run route -n get -inet 10.20.0.0/16", "run route -q -n delete -inet 10.20.0.0/16", "run route -n get -inet 10.20.0.0/16",
	}
	if !slices.Equal(m.Calls, want) || len(ran.Rejects) != 0 || m.routes.At(corp) != "none" {
		t.Errorf("calls = %q, rejects = %v, table = %q", m.Calls, ran.Rejects, m.routes.At(corp))
	}
	// A route that took the reject's place is not the daemon's to delete.
	m = newMac(routetest.Into(corp, "utun5"))
	ran = RunRoutes(context.Background(), m, tunnel.RoutePlan{Unreject: []netip.Prefix{corp}}, "utun4", []netip.Prefix{corp})
	if slices.Contains(m.Calls, "run route -q -n delete -inet 10.20.0.0/16") || len(ran.Rejects) != 0 || m.routes.At(corp) != "utun5" {
		t.Errorf("calls = %q, rejects = %v, table = %q", m.Calls, ran.Rejects, m.routes.At(corp))
	}
}
