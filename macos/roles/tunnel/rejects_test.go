package tunnel_test

import (
	"context"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/tunnel"
	"github.com/zadykian/ws/macos/roles/tunnel/daemon/routing/routetest"
)

var (
	corp = netip.MustParsePrefix("10.20.0.0/16")
	wide = netip.MustParsePrefix("10.0.0.0/8")
)

// rejectsMachine is yieldMachine on a routing table. route answers from it, but a line that a test
// scripts.
type rejectsMachine struct {
	*effecttest.Machine
	routes *routetest.Table
}

func onTable(m *effecttest.Machine, routes ...routetest.Route) rejectsMachine {
	return rejectsMachine{Machine: m, routes: routetest.New(routes...)}
}

func (m rejectsMachine) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return m.answer(ctx, "run ", m.Machine.Run, name, args)
}

func (m rejectsMachine) RunRoot(ctx context.Context, name string, args ...string) ([]byte, error) {
	return m.answer(ctx, "root ", m.Machine.RunRoot, name, args)
}

func (m rejectsMachine) answer(ctx context.Context, kind string, run func(context.Context, string, ...string) ([]byte, error),
	name string, args []string) ([]byte, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	if _, scripted := m.Results[line]; !scripted {
		if r, ok := m.routes.Answer(name, args); ok {
			m.Calls = append(m.Calls, kind+line)
			return r.Out, r.Err
		}
	}
	return run(ctx, name, args...)
}

// noDaemon is a Mac with no daemon installed, as after the last remove, with record as the
// networks of RejectsFile.
func noDaemon(record string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Files[tunnel.RejectsFile] = []byte(record)
	return m
}

const deleteCorp = "root route -q -n delete -inet 10.20.0.0/16"

func TestYieldRecordsItsNetworksBeforeTheYield(t *testing.T) {
	m := yieldMachine()
	m.Files[tunnel.RejectsFile] = []byte("192.168.5.0/24\n")
	pauses := 0
	y := tunnel.Yielder{M: onTable(m), Sleep: takes(m, "10.20.0.0/16", &pauses, "ws", "lab")}
	if err := y.Yield(context.Background(), yielded[:1]); err != nil {
		t.Fatal(err)
	}
	record := slices.Index(m.Calls, "write root "+tunnel.RejectsFile+" 644")
	if yield := slices.Index(m.Calls, "write root "+tunnel.YieldFile+" 644"); record < 0 || yield < record {
		t.Errorf("calls = %q, want the record written before the yield", m.Calls)
	}
	// 192.168.5.0/24 has no reject standing, so the record keeps the yield alone.
	if got := string(m.Files[tunnel.RejectsFile]); got != "10.20.0.0/16\n" {
		t.Errorf("the record = %q, want the yield", got)
	}
}

func TestATakeBackRemovesARejectThatNoDaemonHolds(t *testing.T) {
	// The last daemon under the yield was removed, and left its reject.
	m := noDaemon("10.20.0.0/16\n")
	mac := onTable(m, routetest.Reject(corp))
	if err := (tunnel.Yielder{M: mac}).Yield(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if mac.routes.At(corp) != "none" || !slices.Contains(m.Calls, deleteCorp) {
		t.Errorf("table at corp = %q, calls = %q, want the reject deleted as root", mac.routes.At(corp), m.Calls)
	}
	if _, ok := m.Files[tunnel.RejectsFile]; ok {
		t.Errorf("kept the record: calls = %q", m.Calls)
	}
}

func TestATakeBackLeavesARouteInTheRejectsPlace(t *testing.T) {
	m := noDaemon("10.20.0.0/16\n")
	mac := onTable(m, routetest.Into(corp, "utun4"))
	if err := (tunnel.Yielder{M: mac}).Yield(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if mac.routes.At(corp) != "utun4" || slices.Contains(m.Calls, deleteCorp) {
		t.Errorf("table at corp = %q, calls = %q, want the route left", mac.routes.At(corp), m.Calls)
	}
}

func TestAMovedYieldRemovesTheRejectThatItNoLongerHolds(t *testing.T) {
	m := noDaemon("10.20.0.0/16\n10.0.0.0/8\n")
	mac := onTable(m, routetest.Reject(corp), routetest.Reject(wide))
	if err := (tunnel.Yielder{M: mac}).Yield(context.Background(), []netip.Prefix{wide}); err != nil {
		t.Fatal(err)
	}
	if mac.routes.At(corp) != "none" || mac.routes.At(wide) != "reject" {
		t.Errorf("table at corp, 10.0.0.0/8 = %q, %q, want the old reject gone", mac.routes.At(corp), mac.routes.At(wide))
	}
	if got := string(m.Files[tunnel.RejectsFile]); got != "10.0.0.0/8\n" {
		t.Errorf("the record = %q, want the yield", got)
	}
}

func TestAFailedTakeBackRemovesNoReject(t *testing.T) {
	m := yieldMachine()
	m.Files[tunnel.RejectsFile] = []byte("10.20.0.0/16\n")
	mac := onTable(m, routetest.Reject(corp))
	// lab's daemon keeps the reject: its network under it would go in clear.
	pauses := 0
	y := tunnel.Yielder{M: mac, Sleep: takes(m, "", &pauses, "ws")}
	m.Files[tunnel.For("lab").State] = []byte("yield=\nyielded=10.20.0.0/16\n")
	if err := y.Yield(context.Background(), nil); err == nil || !strings.Contains(err.Error(), "the daemon of lab") {
		t.Errorf("err = %v, want lab's daemon named", err)
	}
	if mac.routes.At(corp) != "reject" || slices.Contains(m.Calls, deleteCorp) || string(m.Files[tunnel.RejectsFile]) != "10.20.0.0/16\n" {
		t.Errorf("table at corp = %q, calls = %q, want the reject and the record kept", mac.routes.At(corp), m.Calls)
	}
}

func TestATakeBackNamesARejectThatItCannotRemove(t *testing.T) {
	m := noDaemon("10.20.0.0/16\n")
	mac := onTable(m, routetest.Reject(corp))
	// The delete exits 0 and changes nothing, as a Mac's route does where it fails.
	m.Results[strings.TrimPrefix(deleteCorp, "root ")] = effecttest.Result{}
	err := tunnel.Yielder{M: mac, Sleep: func(time.Duration) {}}.Yield(context.Background(), nil)
	if err == nil || !strings.Contains(err.Error(), "cannot remove the -reject route to 10.20.0.0/16") {
		t.Errorf("err = %v, want the reject named", err)
	}
	if got := string(m.Files[tunnel.RejectsFile]); got != "10.20.0.0/16\n" {
		t.Errorf("the record = %q, want the reject kept for the next call", got)
	}
}
