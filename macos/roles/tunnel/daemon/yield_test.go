package daemon

import (
	"context"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/tunnel/daemon/routing/routetest"
	tunnel "github.com/zadykian/ws/macos/roles/tunnel/plan"
)

var (
	corp   = netip.MustParsePrefix("10.20.0.0/16")
	office = []netip.Prefix{corp, far}
)

// withOffice gives the rig's routes.d the networks of office.
func withOffice(r *rig) {
	r.m.Files[dir+"/routes.d/office"] = []byte("10.20.0.0/16\n172.16.0.0/12\n")
	r.m.table["ls -1 "+dir+"/routes.d"] = effecttest.Result{Out: []byte("office\n")}
}

// stateOf writes the rig's state and reads it back.
func stateOf(t *testing.T, r *rig) tunnel.State {
	r.writeState(context.Background())
	s, err := tunnel.ParseState(string(r.m.Files[r.Paths.State]))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestADaemonThatStartsWithAYieldLeavesItsNetworksOut(t *testing.T) {
	r := newRig(confAll)
	r.CheckEvery = time.Hour
	r.m.table["ifconfig"] = effecttest.Result{Out: []byte(ifaces)}
	withOffice(r)
	r.m.Files[paths.Yield] = []byte("10.20.0.0/16\n")
	r.dev.get = peerText("10.77.0.1:51820", t0)
	if err := r.play(Check); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(r.m.runs, "route -q -n add -inet 10.20.0.0/16 -interface utun4") {
		t.Errorf("routed the yielded network: commands = %q", r.m.runs)
	}
	if got := r.dev.sets[len(r.dev.sets)-1]; strings.Contains(got, "10.20.0.0/16") || !strings.Contains(got, "172.16.0.0/12") {
		t.Errorf("last set = %q, want AllowedIPs without the yielded network", got)
	}
	if want := "leaves 10.20.0.0/16 out, as it yields 10.20.0.0/16 to another owner"; !slices.Contains(r.lines(), want) {
		t.Errorf("log = %q, want %q", r.lines(), want)
	}
	if s := stateOf(t, r); !slices.Equal(s.Routes, []netip.Prefix{far}) || !slices.Equal(s.Yielded, []netip.Prefix{corp}) {
		t.Errorf("state = %q, want routes %v and yielded %v", s.Encode(), far, corp)
	}
	if r.m.routes.At(corp) != "reject" || r.m.routes.At(far) != "utun4" {
		t.Errorf("table at corp, far = %q, %q, want a reject and the route", r.m.routes.At(corp), r.m.routes.At(far))
	}
}

func TestADaemonWithNoNetworkUnderTheYieldTakesItAndYieldsNone(t *testing.T) {
	r := onTheCable(t)
	withOffice(r)
	ctx := context.Background()
	r.reload(ctx)
	r.m.Files[paths.Yield] = []byte("192.0.2.0/24\n")
	r.reload(ctx)
	s := stateOf(t, r)
	if !s.Took([]netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}) || len(s.Yielded) != 0 || !slices.Equal(s.Routes, office) {
		t.Errorf("state = %q, want the yield taken, no reject and the routes whole", s.Encode())
	}
	if got := s.Format(t0, tunnel.Stats{}); strings.Contains(got, "yielded") {
		t.Errorf("status = %q, want no network yielded", got)
	}
}

func TestReloadYieldsANetworkAndTakesItBack(t *testing.T) {
	r := onTheCable(t)
	withOffice(r)
	ctx := context.Background()
	r.reload(ctx)
	r.m.Files[paths.Yield] = []byte("10.20.0.0/16\n")
	r.reload(ctx)
	if !slices.Contains(r.m.runs, "route -q -n delete -inet 10.20.0.0/16") {
		t.Errorf("kept the yielded network's route: commands = %q", r.m.runs)
	}
	if s := stateOf(t, r); !slices.Equal(s.Routes, []netip.Prefix{far}) || !slices.Equal(s.Yielded, []netip.Prefix{corp}) ||
		r.m.routes.At(corp) != "reject" {
		t.Errorf("state with the yield = %q, table at corp = %q", s.Encode(), r.m.routes.At(corp))
	}
	delete(r.m.Files, paths.Yield)
	r.m.runs = nil
	r.reload(ctx)
	if !slices.Contains(r.m.runs, "route -q -n add -inet 10.20.0.0/16 -interface utun4") {
		t.Errorf("did not take the network back: commands = %q", r.m.runs)
	}
	// The add over the daemon's own reject takes its place: the network is routed, not in clear.
	if s := stateOf(t, r); !slices.Equal(s.Routes, office) || len(s.Yielded) != 0 || r.m.routes.At(corp) != "utun4" {
		t.Errorf("state once the yield is gone = %q, table at corp = %q", s.Encode(), r.m.routes.At(corp))
	}
	if got := r.dev.sets[len(r.dev.sets)-1]; !strings.Contains(got, "10.20.0.0/16") {
		t.Errorf("last set = %q, want AllowedIPs with the network again", got)
	}
}

// rejectAt is the line that adds a -reject route at corp, and getCorp the one that reads its route.
const (
	rejectAt = "route -q -n add -inet 10.20.0.0/16 127.0.0.1 -reject"
	getCorp  = "route -n get -inet 10.20.0.0/16"
)

func TestAYieldLeavesARejectThatATakeBackKeepsWhereItFails(t *testing.T) {
	r := onTheCable(t)
	withOffice(r)
	ctx := context.Background()
	r.reload(ctx)
	r.m.Files[paths.Yield] = []byte("10.20.0.0/16\n")
	r.m.runs = nil
	r.reload(ctx)
	del := slices.Index(r.m.runs, "route -q -n delete -inet 10.20.0.0/16")
	if rej := slices.Index(r.m.runs, rejectAt); del < 0 || rej < del {
		t.Fatalf("want a reject once the route is gone: commands = %q", r.m.runs)
	}
	// The take-back's add exits 0 and changes nothing, over the reject and after its delete too.
	add := "route -q -n add -inet 10.20.0.0/16 -interface utun4"
	r.m.table[add] = effecttest.Result{}
	delete(r.m.Files, paths.Yield)
	r.m.runs = nil
	r.reload(ctx)
	want := []string{add, getCorp, getCorp, "route -q -n delete -inet 10.20.0.0/16", getCorp, add, getCorp, rejectAt, getCorp}
	if i := slices.Index(r.m.runs, add); i < 0 || !slices.Equal(r.m.runs[i:min(i+len(want), len(r.m.runs))], want) {
		t.Errorf("commands = %q, want %q: the reject back in place", r.m.runs, want)
	}
	if n := slices.Index(r.m.runs, rejectAt); slices.Contains(r.m.runs[n+1:], "route -q -n delete -inet 10.20.0.0/16") {
		t.Errorf("removed the reject that it put back: commands = %q", r.m.runs)
	}
	// The reject still stands for the yield, so the state keeps it. A caller that waits for the
	// take-back must not read it as done.
	s := stateOf(t, r)
	if !slices.Equal(s.Routes, []netip.Prefix{far}) || !slices.Equal(r.rejects, []netip.Prefix{corp}) ||
		!slices.Equal(s.Yielded, []netip.Prefix{corp}) || r.m.routes.At(corp) != "reject" {
		t.Errorf("state = %q, rejects = %v, table at corp = %q, want the reject kept as yielded",
			s.Encode(), r.rejects, r.m.routes.At(corp))
	}
}

func TestAYieldWhoseRejectFailsKeepsTheRouteAndIsNotTaken(t *testing.T) {
	r := onTheCable(t)
	withOffice(r)
	ctx := context.Background()
	r.reload(ctx)
	// The reject's add exits 0 and changes nothing, so corp's route would leave corp in clear.
	r.m.table[rejectAt] = effecttest.Result{}
	r.m.Files[paths.Yield] = []byte("10.20.0.0/16\n")
	r.reload(ctx)
	s := stateOf(t, r)
	if r.m.routes.At(corp) != "utun4" || !slices.Contains(s.Routes, corp) || len(s.Yield) != 0 ||
		s.Took([]netip.Prefix{corp}) {
		t.Errorf("state = %q, table at corp = %q, want corp routed and the yield not taken", s.Encode(), r.m.routes.At(corp))
	}
	// The next read tries again, and the reject takes the route's place.
	delete(r.m.table, rejectAt)
	r.reload(ctx)
	if s := stateOf(t, r); r.m.routes.At(corp) != "reject" || slices.Contains(s.Routes, corp) || !s.Took([]netip.Prefix{corp}) {
		t.Errorf("state = %q, table at corp = %q, want the yield taken", s.Encode(), r.m.routes.At(corp))
	}
}

func TestReloadPutsBackARejectThatAnotherProgramDeleted(t *testing.T) {
	r := onTheCable(t)
	withOffice(r)
	ctx := context.Background()
	r.reload(ctx)
	r.m.Files[paths.Yield] = []byte("10.20.0.0/16\n")
	r.reload(ctx)
	// ikeward's off, run by hand, takes its floor, which is the daemon's reject.
	r.m.routes.Answer("route", []string{"-q", "-n", "delete", "-inet", corp.String()})
	r.m.runs = nil
	r.reload(ctx)
	if !slices.Contains(r.m.runs, rejectAt) || r.m.routes.At(corp) != "reject" || !slices.Equal(r.rejects, []netip.Prefix{corp}) {
		t.Errorf("commands = %q, table at corp = %q, rejects = %v, want the reject back", r.m.runs, r.m.routes.At(corp), r.rejects)
	}
	if want := "finds the -reject route to 10.20.0.0/16 gone"; !slices.Contains(r.lines(), want) {
		t.Errorf("log = %q, want %q", r.lines(), want)
	}
}

func TestAMovedYieldRejectsAtTheNewFloorAndLeavesTheOld(t *testing.T) {
	r := onTheCable(t)
	withOffice(r)
	ctx := context.Background()
	r.reload(ctx)
	r.m.Files[paths.Yield] = []byte("10.20.0.0/16\n")
	r.reload(ctx)
	// The network is out of the routes already, so only the held prefix says where its reject goes.
	r.m.Files[paths.Yield] = []byte("10.0.0.0/8\n")
	r.m.runs = nil
	r.reload(ctx)
	if !slices.Contains(r.m.runs, "route -q -n add -inet 10.0.0.0/8 127.0.0.1 -reject") {
		t.Errorf("commands = %q, want the reject at 10.0.0.0/8", r.m.runs)
	}
	// The old reject may be another daemon's too: the Yielder removes it, once each daemon took
	// the yield.
	if slices.Contains(r.m.runs, "route -q -n delete -inet 10.20.0.0/16") || r.m.routes.At(corp) != "reject" {
		t.Errorf("commands = %q, table at corp = %q, want the old reject left", r.m.runs, r.m.routes.At(corp))
	}
	if want := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}; !slices.Equal(r.rejects, want) ||
		r.m.routes.At(want[0]) != "reject" || !stateOf(t, r).Took(want) {
		t.Errorf("rejects = %v, table at 10.0.0.0/8 = %q, want %v and the yield taken",
			r.rejects, r.m.routes.At(want[0]), want)
	}
}

func TestADaemonThatRestartsUnderAYieldTakesTheRejectThatStands(t *testing.T) {
	r := newRig(confAll)
	r.CheckEvery = time.Hour
	r.m.table["ifconfig"] = effecttest.Result{Out: []byte(ifaces)}
	withOffice(r)
	r.m.Files[paths.Yield] = []byte("10.20.0.0/16\n")
	r.m.routes = routetest.New(routetest.Reject(corp))
	r.dev.get = peerText("10.77.0.1:51820", t0)
	if err := r.play(Check); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.rejects, []netip.Prefix{corp}) {
		t.Errorf("rejects = %v, want %v: the reject of the daemon before it", r.rejects, corp)
	}
	delete(r.m.Files, paths.Yield)
	r.m.runs = nil
	r.reload(context.Background())
	if !slices.Contains(r.m.runs, "route -q -n delete -inet 10.20.0.0/16") || r.m.routes.At(corp) != "utun4" {
		t.Errorf("commands = %q, table at corp = %q, want the route in the reject's place", r.m.runs, r.m.routes.At(corp))
	}
}

func TestStopRemovesNoReject(t *testing.T) {
	r := onTheCable(t)
	withOffice(r)
	ctx := context.Background()
	r.reload(ctx)
	r.m.Files[paths.Yield] = []byte("10.20.0.0/16\n")
	r.reload(ctx)
	r.m.runs = nil
	// With the yield, the reject is the other owner's floor as well. Without it, it may be another
	// daemon's: the Yielder removes it, once each daemon took the yield back.
	r.stop()
	delete(r.m.Files, paths.Yield)
	r.stop()
	if slices.ContainsFunc(r.m.runs, func(c string) bool { return strings.HasPrefix(c, "route ") }) ||
		r.m.routes.At(corp) != "reject" {
		t.Errorf("commands = %q, table at corp = %q, want the reject left", r.m.runs, r.m.routes.At(corp))
	}
}
