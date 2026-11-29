package daemon

import (
	"context"
	"io/fs"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/tunnel"
	"github.com/zadykian/ws/macos/roles/tunnel/daemon/routing/routetest"
)

// fleet is a Mac with the daemons of several servers on one routing table, as the Yielder meets
// them. launchd's SIGHUP has a daemon read its settings again, and the yield that the Yielder
// writes as root reaches each daemon, which reads as root.
type fleet struct {
	*effecttest.Machine
	routes *routetest.Table
	rigs   map[string]*rig // by the daemon's label
	// at is the network whose route seen notes as each daemon reads again.
	at   netip.Prefix
	seen []string
}

// server is a daemon of the fleet: its server's name, its utun and its routes.d's one file.
type server struct{ name, tun, routes string }

// newFleet starts a daemon for each server, in order, on the cable and on one table.
func newFleet(t *testing.T, servers ...server) *fleet {
	f := &fleet{Machine: effecttest.NewMachine(), routes: routetest.New(), rigs: map[string]*rig{}}
	f.Dirs["/Library/LaunchDaemons"] = 0o755
	for _, s := range servers {
		d := tunnel.For(s.name)
		f.Files[d.Plist] = []byte("x")
		f.Results["launchctl print system/"+d.Label] = effecttest.Result{}
		f.Results["launchctl kill SIGHUP system/"+d.Label] = effecttest.Result{}
		r := newRig(confAll)
		r.Tun, r.Paths.State, r.m.routes, r.CheckEvery = s.tun, d.State, f.routes, time.Hour
		r.m.table["ifconfig"] = effecttest.Result{Out: []byte(ifaces)}
		r.m.Files[dir+"/routes.d/office"] = []byte(s.routes)
		r.m.table["ls -1 "+dir+"/routes.d"] = effecttest.Result{Out: []byte("office\n")}
		r.dev.get = peerText("10.77.0.1:51820", t0)
		if err := r.play(Check); err != nil {
			t.Fatal(err)
		}
		f.rigs[d.Label] = r
	}
	return f
}

// yielder is the Yielder on the fleet, with no wait between its reads.
func (f *fleet) yielder() tunnel.Yielder { return tunnel.Yielder{M: f, Sleep: func(time.Duration) {}} }

func (f *fleet) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if r, ok := f.routes.Answer(name, args); ok {
		f.Calls = append(f.Calls, "run "+strings.Join(append([]string{name}, args...), " "))
		return r.Out, r.Err
	}
	return f.Machine.Run(ctx, name, args...)
}

// RunRoot has a signalled daemon read again before it answers, and takes a removed file from
// each daemon too.
func (f *fleet) RunRoot(ctx context.Context, name string, args ...string) ([]byte, error) {
	if r, ok := f.routes.Answer(name, args); ok {
		f.Calls = append(f.Calls, "root "+strings.Join(append([]string{name}, args...), " "))
		return r.Out, r.Err
	}
	if label, ok := strings.CutPrefix(args[len(args)-1], "system/"); ok && name == "launchctl" && args[0] == "kill" {
		r := f.rigs[label]
		r.reload(ctx)
		f.seen = append(f.seen, strings.TrimPrefix(label, tunnel.LabelPrefix)+": "+f.routes.At(f.at))
	}
	if name == "rm" {
		for _, r := range f.rigs {
			for _, a := range args {
				delete(r.m.Files, a)
			}
		}
	}
	return f.Machine.RunRoot(ctx, name, args...)
}

func (f *fleet) WriteRootFile(path string, data []byte, perm fs.FileMode) error {
	for _, r := range f.rigs {
		r.m.Files[path] = slices.Clone(data)
	}
	return f.Machine.WriteRootFile(path, data, perm)
}

// ReadFile reads a daemon's state from its rig.
func (f *fleet) ReadFile(path string) ([]byte, error) {
	for _, r := range f.rigs {
		if r.Paths.State != path {
			continue
		}
		if data, ok := r.m.Files[path]; ok {
			return data, nil
		}
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	}
	return f.Machine.ReadFile(path)
}

var (
	wide = netip.MustParsePrefix("10.0.0.0/8")
	labs = netip.MustParsePrefix("10.30.0.0/16")
)

// A floor wider than a network whose add fails at the take-back. No route of the network's own
// stands, so the reject stays, and the Yielder names the daemon.
func TestAFailedTakeBackUnderAWiderFloorKeepsTheReject(t *testing.T) {
	f := newFleet(t, server{"ws", "utun4", "10.20.0.0/16\n172.16.0.0/12\n"})
	ctx := context.Background()
	if err := f.yielder().Yield(ctx, []netip.Prefix{wide}); err != nil || f.routes.At(wide) != "reject" {
		t.Fatalf("yield = %v, table at 10.0.0.0/8 = %q", err, f.routes.At(wide))
	}
	// The add exits 0 and changes nothing, as a Mac's route does where it fails.
	f.rigs[tunnel.For("ws").Label].m.table["route -q -n add -inet 10.20.0.0/16 -interface utun4"] = effecttest.Result{}
	err := f.yielder().Yield(ctx, nil)
	if err == nil || !strings.Contains(err.Error(), "the daemon of ws has not taken the yield") {
		t.Errorf("take-back = %v, want ws's daemon named", err)
	}
	if f.routes.At(wide) != "reject" || f.routes.At(corp) != "none" {
		t.Errorf("table at 10.0.0.0/8, corp = %q, %q, want the reject kept: corp would go in clear",
			f.routes.At(wide), f.routes.At(corp))
	}
	if got := string(f.Files[tunnel.RejectsFile]); got != "10.0.0.0/8\n" {
		t.Errorf("the record = %q, want the reject kept for the next take-back", got)
	}
}

// A floor whose reject fails, where no route stands at it: the network under it keeps its route,
// and the Yielder names the daemon.
func TestAYieldWhoseRejectFailsNamesTheDaemon(t *testing.T) {
	f := newFleet(t, server{"ws", "utun4", "10.20.0.0/16\n"})
	f.rigs[tunnel.For("ws").Label].m.table["route -q -n add -inet 10.0.0.0/8 127.0.0.1 -reject"] = effecttest.Result{}
	err := f.yielder().Yield(context.Background(), []netip.Prefix{wide})
	if err == nil || !strings.Contains(err.Error(), "the daemon of ws has not taken the yield") {
		t.Errorf("yield = %v, want ws's daemon named", err)
	}
	if f.routes.At(corp) != "utun4" || f.routes.At(wide) != "none" {
		t.Errorf("table at corp, 10.0.0.0/8 = %q, %q, want corp still routed", f.routes.At(corp), f.routes.At(wide))
	}
}

// Two daemons whose networks lie under one floor share its reject. The first to take its network
// back leaves the reject to the other, and the Yielder removes it once both routed.
func TestTwoDaemonsUnderOneFloorKeepItsRejectUntilBothRouted(t *testing.T) {
	f := newFleet(t, server{"ws", "utun4", "10.20.0.0/16\n"}, server{"lab", "utun5", "10.30.0.0/16\n"})
	ctx := context.Background()
	f.at = wide
	if err := f.yielder().Yield(ctx, []netip.Prefix{wide}); err != nil {
		t.Fatal(err)
	}
	if f.routes.At(wide) != "reject" || f.routes.At(corp) != "none" || f.routes.At(labs) != "none" {
		t.Fatalf("table at 10.0.0.0/8, corp, lab's = %q, %q, %q, want the floor's reject alone",
			f.routes.At(wide), f.routes.At(corp), f.routes.At(labs))
	}
	f.seen = nil
	if err := f.yielder().Yield(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if want := []string{"lab: reject", "ws: reject"}; !slices.Equal(f.seen, want) {
		t.Errorf("the reject after each take-back = %q, want %q: the other's network would go in clear", f.seen, want)
	}
	if f.routes.At(corp) != "utun4" || f.routes.At(labs) != "utun5" || f.routes.At(wide) != "none" {
		t.Errorf("table at corp, lab's, 10.0.0.0/8 = %q, %q, %q, want both routed and no reject",
			f.routes.At(corp), f.routes.At(labs), f.routes.At(wide))
	}
	if _, ok := f.Files[tunnel.RejectsFile]; ok {
		t.Errorf("kept the record once no reject stands")
	}
}

// Another server's daemon routes the network at the take-back, as its own route stands first. The
// daemon whose add then fails keeps no reject, as none stands, and the Yielder passes.
func TestATakeBackThatAnotherDaemonRoutesKeepsNoReject(t *testing.T) {
	f := newFleet(t, server{"ws", "utun4", "10.20.0.0/16\n"}, server{"lab", "utun5", "10.20.0.0/16\n"})
	ctx := context.Background()
	if err := f.yielder().Yield(ctx, []netip.Prefix{corp}); err != nil || f.routes.At(corp) != "reject" {
		t.Fatalf("yield = %v, table at corp = %q", err, f.routes.At(corp))
	}
	if err := f.yielder().Yield(ctx, nil); err != nil {
		t.Errorf("take-back = %v, want a pass: corp is routed", err)
	}
	if f.routes.At(corp) != "utun5" {
		t.Errorf("table at corp = %q, want lab's route", f.routes.At(corp))
	}
}
