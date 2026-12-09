package daemon

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/ubuntu/handles"
	incusrole "github.com/zadykian/ws/ubuntu/roles/incus"
)

const (
	addA2    = "add element bridge ws_sources owned4 { 10.100.0.20 . \"ws-f7\" }\n"
	addA2VPN = "add element ip ws_guest_out vpn4 { 10.100.0.20 }\n"
)

// tablesHost is a service whose one part is the tables'. a's NIC takes acls, and its fork a-2's,
// at 10.100.0.20, forkACLs. b holds its fork b-1 at 10.100.0.21.
func tablesHost(t *testing.T, acls, forkACLs string, status string) (*Service, *effecttest.Machine, Part) {
	svc, m, _ := lifecycleHost(t)
	a := guestA()
	a.ExpandedDevices = map[string]map[string]string{"eth0": {"type": "nic", "ipv4.address": "10.100.0.10", "security.acls": acls}}
	fork := Instance{Name: "a-2", Status: status, Config: map[string]string{KeyID: "900007", KeyParent: "a", KeyBorn: "2026-12-05T10:00:00Z"},
		ExpandedDevices: map[string]map[string]string{"eth0": {"type": "nic", "ipv4.address": "10.100.0.20", "security.acls": forkACLs}}}
	b := Instance{Name: "b", Status: "Running", Config: map[string]string{KeyID: "900002"}}
	b1 := Instance{Name: "b-1", Status: "Running", Config: map[string]string{KeyID: "900008", KeyParent: "b", KeyBorn: "2026-12-05T10:00:00Z"},
		ExpandedDevices: map[string]map[string]string{"eth0": {"type": "nic", "ipv4.address": "10.100.0.21"}}}
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, a, fork, b, b1)}
	m.Results["nft -f -"] = effecttest.Result{}
	part := tablesPart(svc)
	svc.Parts = []Part{part}
	return svc, m.Machine, part
}

// setsFile is the fork service's file of the sets, as the machine holds it.
func setsFile(t *testing.T, m *effecttest.Machine) string {
	data, err := m.ReadFile(handles.ForkSets)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestStartAddsBothElementsAndWritesTheFile(t *testing.T) {
	_, m, part := tablesHost(t, handles.VPNACL+",ws-ingress", handles.VPNACL+",ws-ingress", "Stopped")
	if err := part.Starting(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if want := []string{addA2 + addA2VPN}; !slices.Equal(m.Inputs, want) {
		t.Errorf("nft got %q, want %q", m.Inputs, want)
	}
	if got := setsFile(t, m); !strings.HasSuffix(got, "\n"+addA2+addA2VPN) || !strings.HasPrefix(got, file.Header("#")+"\n") {
		t.Errorf("file = %q, want the header and both elements", got)
	}
	if mode := m.Modes[handles.ForkSets]; mode != 0o600 {
		t.Errorf("file's mode = %o, want 600", mode)
	}
}

func TestStopDestroysThemAndRewritesTheFile(t *testing.T) {
	_, m, part := tablesHost(t, handles.VPNACL, handles.VPNACL, "Running")
	if err := part.Starting(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if err := part.Stopped(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	want := "destroy element bridge ws_sources owned4 { 10.100.0.20 . \"ws-f7\" }\ndestroy element ip ws_guest_out vpn4 { 10.100.0.20 }\n"
	if len(m.Inputs) != 2 || m.Inputs[1] != want {
		t.Errorf("nft got %q, want %q last", m.Inputs, want)
	}
	if got := setsFile(t, m); strings.Contains(got, "element") {
		t.Errorf("file = %q, want no element", got)
	}
}

// A fork whose root guest takes no VPN stays out of vpn4.
func TestAnotherGuestsForkStaysOutOfVPN4(t *testing.T) {
	_, m, part := tablesHost(t, "", "", "Running")
	if err := part.Started(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if want := []string{addA2}; !slices.Equal(m.Inputs, want) {
		t.Errorf("nft got %q, want %q", m.Inputs, want)
	}
}

// A fork's NIC takes its root guest's ACLs as it starts, where the root's changed since the copy.
// The root may have become the VPN's guest, or left it.
func TestForkTakesItsRootsACLs(t *testing.T) {
	_, m, part := tablesHost(t, handles.VPNACL+",ws-ingress", "", "Stopped")
	set := "incus config device set a-2 eth0 security.acls=" + handles.VPNACL + ",ws-ingress"
	m.Results[set] = effecttest.Result{}
	if err := part.Starting(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if at := called(m.Calls, "run "+set); at < 0 || at > called(m.Calls, "run nft") {
		t.Errorf("calls = %q, want %s before the sets", m.Calls, set)
	}
	if want := []string{addA2 + addA2VPN}; !slices.Equal(m.Inputs, want) {
		t.Errorf("nft got %q, want %q", m.Inputs, want)
	}
	_, m, part = tablesHost(t, "", handles.VPNACL, "Stopped")
	unset := "incus config device unset a-2 eth0 security.acls"
	m.Results[unset] = effecttest.Result{}
	if err := part.Starting(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if called(m.Calls, "run "+unset) < 0 || !slices.Equal(m.Inputs, []string{addA2}) {
		t.Errorf("calls = %q, nft %q; want the ACLs unset and no vpn4", m.Calls, m.Inputs)
	}
}

// Reconcile writes the file from the running forks and adds them, and destroys what it kept of a
// fork that no longer runs.
func TestReconcileWritesTheFileFromTheRunningForks(t *testing.T) {
	_, m, part := tablesHost(t, handles.VPNACL, handles.VPNACL, "Running")
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	both := "add element bridge ws_sources owned4 { 10.100.0.20 . \"ws-f7\", 10.100.0.21 . \"ws-f8\" }\n" + addA2VPN
	if !slices.Equal(m.Inputs, []string{both}) || !strings.HasSuffix(setsFile(t, m), "\n"+both) {
		t.Errorf("nft got %q, file %q", m.Inputs, setsFile(t, m))
	}
	_, stopped, _ := tablesHost(t, handles.VPNACL, handles.VPNACL, "Stopped")
	m.Results[listCommand] = stopped.Results[listCommand]
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got := m.Inputs[len(m.Inputs)-1]; !strings.HasPrefix(got, "destroy element bridge ws_sources owned4 { 10.100.0.20 . \"ws-f7\" }\n") {
		t.Errorf("nft got %q, want a-2's elements destroyed first", got)
	}
	if strings.Contains(setsFile(t, m), "10.100.0.20") {
		t.Errorf("file = %q, want no a-2", setsFile(t, m))
	}
}

// A fork that the service is starting keeps its members, which its Starting added before Incus
// lists it as running.
func TestReconcileKeepsAForkThatTheServiceStarts(t *testing.T) {
	svc, m, part := tablesHost(t, "", "", "Stopped")
	svc.events.begin("a-2", true)
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(m.Inputs, ""); strings.Contains(got, "destroy") || !strings.Contains(got, `10.100.0.20 . "ws-f7"`) {
		t.Errorf("nft got %q, want a-2's member added and none destroyed", m.Inputs)
	}
}

func TestRootWalksUpToTheListedGuest(t *testing.T) {
	tree := treeOf(t, family(t))
	for name, want := range map[string]string{"a": "a", "a-1": "a", "a-1-1": "a", "b-1": "b", "gone": ""} {
		if got, _ := tree.Root(name); got != want {
			t.Errorf("Root(%s) = %q, want %q", name, got, want)
		}
	}
	orphan := treeOf(t, incusList(t, held{name: "x-1", id: 900009, parent: "x"}))
	if got, ok := orphan.Root("x-1"); ok {
		t.Errorf("an orphan's root = %q, want none", got)
	}
}

// Reconcile gives a running fork its root's ACLs, and puts it in vpn4 by them: the VPN may have
// moved to another guest since the fork started.
func TestReconcileGivesARunningForkItsRootsACLs(t *testing.T) {
	_, m, part := tablesHost(t, "ws-egress,ws-ingress", handles.VPNACL+",ws-ingress", "Running")
	set := "incus config device set a-2 eth0 security.acls=ws-egress,ws-ingress"
	m.Results[set] = effecttest.Result{}
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(m.Inputs, ""); called(m.Calls, "run "+set) < 0 || strings.Contains(got, "vpn4") {
		t.Errorf("calls = %q, nft %q; want a's ACLs set and no vpn4", m.Calls, m.Inputs)
	}
}

// A fork that the service started, and that stopped with no event, loses its members at the next
// reconcile.
func TestReconcileDestroysAStartedForkThatStopped(t *testing.T) {
	svc, m, part := tablesHost(t, "", "", "Stopped")
	m.Results["incus start a-2"] = effecttest.Result{}
	m.Results["incus exec a-2 -- sh -c "+incusrole.ReadyScript] = effecttest.Result{}
	if err := svc.Start(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got := m.Inputs[len(m.Inputs)-1]; !strings.HasPrefix(got, "destroy element bridge ws_sources owned4 { 10.100.0.20 . \"ws-f7\" }\n") {
		t.Errorf("nft got %q last, want a-2's members destroyed", got)
	}
}

// listing runs during, once, as the machine lists the instances.
type listing struct {
	effect.Machine
	once   sync.Once
	during func()
}

func (l *listing) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if name == "incus" && len(args) > 0 && args[0] == "list" {
		l.once.Do(l.during)
	}
	return l.Machine.Run(ctx, name, args...)
}

// A stop's drop that comes while reconcile lists the instances is not undone by that list.
func TestReconcileUndoesNoDropDuringItsList(t *testing.T) {
	svc, m, part := tablesHost(t, "", "", "Running")
	if err := part.Started(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	dropped := make(chan error, 1)
	svc.M = &listing{Machine: svc.M, during: func() {
		go func() { dropped <- part.Stopped(t.Context(), forkOf) }()
		select {
		case err := <-dropped:
			dropped <- err
		case <-time.After(300 * time.Millisecond):
		}
	}}
	if err := part.Reconcile(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if err := <-dropped; err != nil {
		t.Fatal(err)
	}
	if got := setsFile(t, m); strings.Contains(got, "10.100.0.20") {
		t.Errorf("file = %q, want no a-2 after its drop", got)
	}
}

// An outside start of a fork that the service stopped finds no address, so it takes no member. The
// later parts' Started still run, and the guard stamps the start, so no older clean answer holds.
func TestOutsideStartWithNoAddressStillStamps(t *testing.T) {
	svc, m, _ := lifecycleHost(t)
	var logs []string
	svc.Log = func(l string) { logs = append(logs, l) }
	fork := Instance{Name: "a-2", Status: "Running", Config: map[string]string{KeyID: "900007", KeyParent: "a", KeyBorn: "2026-12-05T10:00:00Z"}}
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), fork)}
	c := &counting{}
	svc.Parts = []Part{tablesPart(svc), guardPart(svc), c.part()}
	svc.event(t.Context(), eventLine("instance-started", "a-2"))
	if ran, _ := c.seen(); called(m.Calls, "run incus config set a-2 "+KeyStarted+"=") < 0 || !slices.Equal(ran, []string{"started a-2"}) {
		t.Errorf("calls = %q, Started ran %q, want the start stamped and the last part's Started", m.Calls, ran)
	}
	if len(logs) != 1 || !strings.Contains(logs[0], "holds no address") {
		t.Errorf("logs = %q, want one that names the missing address", logs)
	}
}

// A running fork deleted outside the service loses its members at the delete's event, as its
// stop's event found it unlisted. No later fork then takes its address in vpn4.
func TestOutsideDeleteDestroysTheForksMembers(t *testing.T) {
	svc, m, part := tablesHost(t, handles.VPNACL, handles.VPNACL, "Running")
	if err := part.Started(t.Context(), forkOf); err != nil {
		t.Fatal(err)
	}
	b := Instance{Name: "b", Status: "Running", Config: map[string]string{KeyID: "900002"}}
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), b)}
	svc.event(t.Context(), eventLine("instance-stopped", "a-2"))
	svc.event(t.Context(), eventLine("instance-deleted", "a-2"))
	svc.wg.Wait()
	if got := m.Inputs[len(m.Inputs)-1]; !strings.Contains(got, "destroy element ip ws_guest_out vpn4 { 10.100.0.20 }") {
		t.Errorf("nft got %q last, want a-2's vpn4 element destroyed", got)
	}
	if got := setsFile(t, m); strings.Contains(got, "10.100.0.20") {
		t.Errorf("file = %q, want no a-2 after its delete", got)
	}
}
