package routing

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/tunnel/daemon/routing/routetest"
	tunnel "github.com/zadykian/ws/macos/roles/tunnel/plan"
)

// mac is effecttest's Machine whose route commands a Mac's table answers. A line that Results
// scripts wins, for an answer that the table never gives.
type mac struct {
	*effecttest.Machine
	routes *routetest.Table
}

func newMac(routes ...routetest.Route) mac {
	return mac{Machine: effecttest.NewMachine(), routes: routetest.New(routes...)}
}

func (m mac) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	if _, scripted := m.Results[line]; !scripted {
		if r, ok := m.routes.Answer(name, args); ok {
			m.Calls = append(m.Calls, "run "+line)
			return r.Out, r.Err
		}
	}
	return m.Machine.Run(ctx, name, args...)
}

func TestRunRoutes(t *testing.T) {
	a, b, c := netip.MustParsePrefix("10.1.0.0/16"), netip.MustParsePrefix("10.2.0.0/16"), netip.MustParsePrefix("10.3.0.0/16")
	d := netip.MustParsePrefix("10.4.0.0/16")
	m := newMac(routetest.Into(a, "utun4"), routetest.Into(b, "utun4"), routetest.Into(c, "utun5"))
	// The delete of a exits 0 and leaves the route, as a Mac's route does where it fails.
	m.Results["route -q -n delete -inet 10.1.0.0/16"] = effecttest.Result{}
	ran := RunRoutes(context.Background(), m, tunnel.RoutePlan{Delete: []netip.Prefix{a, b}, Add: []netip.Prefix{c, d}}, "utun4", nil)
	if !slices.Equal(ran.Failed, []netip.Prefix{c}) {
		t.Errorf("failed = %v, want [%v]", ran.Failed, c)
	}
	if !slices.Equal(ran.Logs, []string{"cannot remove the route to 10.1.0.0/16"}) {
		t.Errorf("logs = %q", ran.Logs)
	}
	want := []string{
		"run route -n get -inet 10.1.0.0/16", "run route -q -n delete -inet 10.1.0.0/16", "run route -n get -inet 10.1.0.0/16",
		"run route -n get -inet 10.2.0.0/16", "run route -q -n delete -inet 10.2.0.0/16", "run route -n get -inet 10.2.0.0/16",
		// A failed add looks for a -reject route in its place, to take the network back.
		"run route -q -n add -inet 10.3.0.0/16 -interface utun4", "run route -n get -inet 10.3.0.0/16",
		"run route -n get -inet 10.3.0.0/16",
		"run route -q -n add -inet 10.4.0.0/16 -interface utun4", "run route -n get -inet 10.4.0.0/16",
	}
	if !slices.Equal(m.Calls, want) {
		t.Errorf("calls = %q, want %q", m.Calls, want)
	}
	if got := []string{m.routes.At(a), m.routes.At(b), m.routes.At(c), m.routes.At(d)}; !slices.Equal(got, []string{"utun4", "none", "utun5", "utun4"}) {
		t.Errorf("table at a, b, c, d = %q", got)
	}
}

func TestRunRoutesDeletesOnTheDaemonsOwnUtunAlone(t *testing.T) {
	own, other, none := netip.MustParsePrefix("10.1.0.0/16"), netip.MustParsePrefix("10.2.0.0/16"), netip.MustParsePrefix("10.3.0.0/16")
	deflt, wider, en0 := netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("10.5.0.0/16"), netip.MustParsePrefix("10.6.0.0/16")
	// Where the network's own route is gone, the default answers, also where a wider route through
	// the daemon's own utun holds it. Neither is the network's to delete.
	eight := netip.MustParsePrefix("10.0.0.0/8")
	m := newMac(routetest.Into(own, "utun4"), routetest.Into(other, "utun5"), routetest.Into(eight, "utun4"),
		routetest.Into(en0, "en0"))
	m.Results["route -n get -inet 10.3.0.0/16"] = effecttest.Result{Err: errors.New("not in table")}
	plan := tunnel.RoutePlan{Delete: []netip.Prefix{own, other, none, deflt, wider, en0}}
	ran := RunRoutes(context.Background(), m, plan, "utun4", nil)
	if len(ran.Failed) != 0 {
		t.Errorf("failed = %v", ran.Failed)
	}
	wantLogs := []string{
		"leaves the route to 10.2.0.0/16 alone: it goes through utun5, not utun4",
		"leaves the route to 10.6.0.0/16 alone: it goes through en0, not utun4",
	}
	if !slices.Equal(ran.Logs, wantLogs) {
		t.Errorf("logs = %q, want %q", ran.Logs, wantLogs)
	}
	for _, call := range m.Calls {
		if strings.HasPrefix(call, "run route -q -n delete") && call != "run route -q -n delete -inet 10.1.0.0/16" {
			t.Errorf("deleted by %q", call)
		}
	}
	if m.routes.At(own) != "none" || m.routes.At(other) != "utun5" || m.routes.At(en0) != "en0" || m.routes.At(eight) != "utun4" {
		t.Errorf("table at own, other, en0, 10.0.0.0/8 = %q, %q, %q, %q", m.routes.At(own), m.routes.At(other),
			m.routes.At(en0), m.routes.At(eight))
	}
}

func TestRunRoutesDeletesAHostRoute(t *testing.T) {
	// A Mac's answer for a /32 may hold no mask line, or a mask of all ones. Each is the route's own.
	bare, ones := netip.MustParsePrefix("10.7.0.9/32"), netip.MustParsePrefix("10.7.0.10/32")
	masked := routetest.Into(ones, "utun4")
	masked.Masked = true
	m := newMac(routetest.Into(bare, "utun4"), masked)
	ran := RunRoutes(context.Background(), m, tunnel.RoutePlan{Delete: []netip.Prefix{bare, ones}}, "utun4", nil)
	if len(ran.Failed) != 0 || len(ran.Logs) != 0 {
		t.Errorf("failed = %v, logs = %q", ran.Failed, ran.Logs)
	}
	if m.routes.At(bare) != "none" || m.routes.At(ones) != "none" {
		t.Errorf("table at the host routes = %q, %q, want both deleted: calls = %q", m.routes.At(bare), m.routes.At(ones), m.Calls)
	}
}
