package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/daemon"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire/wiretest"
)

// forkServer answers each call at a fake service with the frame that reply gives, and returns the
// socket's path.
func forkServer(t *testing.T, typ wire.Type, reply any) string {
	return wiretest.Serve(t, func(conn net.Conn, _ wire.Request) {
		payload, _ := json.Marshal(reply)
		_ = wire.WriteFrame(conn, typ, payload)
	})
}

// reply wraps data as a service's reply.
func reply(t *testing.T, data any) wire.Reply {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return wire.Reply{Data: raw}
}

func runForks(t *testing.T, socket string, args ...string) (string, error) {
	t.Helper()
	c := newForksCmd(enginecli.Env{Machine: effecttest.NewMachine()}, socket, nil)
	var out bytes.Buffer
	c.SetArgs(args)
	c.SetOut(&out)
	c.SetErr(&bytes.Buffer{})
	err := c.Execute()
	return out.String(), err
}

// The service takes the bridge and the listed guests' addresses, so that no fork's start gives one
// of them.
func TestForksServePassesBridgeAndReserved(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte(`WS_SLOT: 9
WS_INCUS_GUESTS:
  - {name: lab, address: 10.99.72.10, cpu: 4, memory: 8GiB, disk: 200GiB, docker: 100GiB}
  - {name: build, address: 10.99.72.11, cpu: 2, memory: 4GiB, disk: 100GiB, docker: 50GiB}
`)
	got, err := forksLimits(enginecli.Env{Machine: m})(t.Context())
	want := []netip.Addr{netip.MustParseAddr("10.99.72.10"), netip.MustParseAddr("10.99.72.11")}
	if err != nil || got.Bridge != netip.MustParsePrefix("10.99.72.1/21") || !reflect.DeepEqual(got.Reserved, want) {
		t.Errorf("limits = %+v, %v", got, err)
	}
}

// The service's limits are WS_FORKS and WS_FORKS_SEMAPHORES in the host's file, and their defaults
// where the file is missing. The default guests, main and review, take .10 and .11 before Incus is
// in, and review runs the rounds.
func TestForksServeUsesTheValues(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	load := forksLimits(enginecli.Env{Machine: m})
	got, err := load(t.Context())
	bridge := netip.MustParsePrefix("10.99.0.1/21")
	reserved := []netip.Addr{netip.MustParseAddr("10.99.0.10"), netip.MustParseAddr("10.99.0.11")}
	want := daemon.Limits{Running: 32, Total: 1024, Depth: 3, Idle: time.Hour, Keep: 14 * 24 * time.Hour, Bridge: bridge,
		Reserved: reserved, Semaphores: map[string]int{}, Review: daemon.Review{Guest: "review", Parallel: 5}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("defaults = %+v, %v, want %+v", got, err, want)
	}
	m.Files[hostVars] = []byte("WS_FORKS: {running: 2, total: 5, depth: 2, idle: 30m, keep: 2d}\nWS_FORKS_SEMAPHORES: {itest: 2}\n")
	got, err = load(t.Context())
	want = daemon.Limits{Running: 2, Total: 5, Depth: 2, Idle: 30 * time.Minute, Keep: 48 * time.Hour, Bridge: bridge,
		Reserved: reserved, Semaphores: map[string]int{"itest": 2}, Review: daemon.Review{Guest: "review", Parallel: 5}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("the file = %+v, %v, want %+v", got, err, want)
	}
	m.Files[hostVars] = []byte("WS_FORKS: {running: 9, total: 5}\n")
	if _, err := load(t.Context()); err == nil || !strings.Contains(err.Error(), hostVars) {
		t.Errorf("a refused file gave %v, want an error that names %s", err, hostVars)
	}
}

// The guest whose own file takes WS_REVIEW runs the review rounds, and two such guests are refused,
// as the host's setup refuses them.
func TestForksServeTakesTheReviewer(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte(`WS_SLOT: 2
WS_INCUS_GUESTS:
  - {name: lab, address: 10.99.16.10, cpu: 4, memory: 8GiB, disk: 200GiB, docker: 100GiB}
  - {name: review, address: 10.99.16.11, cpu: 2, memory: 4GiB, disk: 100GiB, docker: 50GiB}
`)
	m.Files["/etc/ws/guests/review/values.yml"] = []byte("WS_REVIEW: {parallel: 2}\n")
	load := forksLimits(enginecli.Env{Machine: m})
	got, err := load(t.Context())
	if err != nil || got.Review != (daemon.Review{Guest: "review", Parallel: 2}) {
		t.Errorf("review = %+v, %v", got.Review, err)
	}
	m.Files["/etc/ws/guests/lab/values.yml"] = []byte("WS_REVIEW: {}\n")
	if _, err := load(t.Context()); err == nil || !strings.Contains(err.Error(), "WS_REVIEW") {
		t.Errorf("two reviewers gave %v", err)
	}
	delete(m.Files, "/etc/ws/guests/review/values.yml")
	if _, err := load(t.Context()); err == nil || !strings.Contains(err.Error(), "WS_REVIEW: null in /etc/ws/guests/review/values.yml") {
		t.Errorf("lab beside review's default gave %v, want the way to turn the default off", err)
	}
	m.Files["/etc/ws/guests/review/values.yml"] = []byte("WS_REVIEW: null\n")
	if got, err := load(t.Context()); err != nil || got.Review.Guest != "lab" {
		t.Errorf("review = %+v, %v, want lab's alone", got.Review, err)
	}
}

func TestForksListPrintsTheService(t *testing.T) {
	t.Parallel()
	sock := forkServer(t, wire.TypeReply, reply(t, wire.ListReply{Forks: []wire.Entry{{Name: "a-1", Parent: "a", State: "running"}}}))
	out, err := runForks(t, sock, "list")
	if err != nil || out != "a-1  a  -  running  -\n" {
		t.Errorf("list = %q, %v", out, err)
	}
}

// A fail leaves with the exit code that the service set.
func TestForksListExitsWithTheFailsExit(t *testing.T) {
	t.Parallel()
	sock := forkServer(t, wire.TypeFail, wire.Fail{Code: "refused", Message: "no", Exit: 77})
	_, err := runForks(t, sock, "list")
	var st engine.ExitStatus
	if !errors.As(err, &st) || st.Code != 77 {
		t.Errorf("err = %v, want exit 77", err)
	}
}

// The host's remove sends the name and its flags by root's socket, and prints each fork that the
// service removed, in its order.
func TestForksRemoveUsesTheRootSocket(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		args []string
		want wire.RemoveRequest
	}{
		{[]string{"remove", "lab-1"}, wire.RemoveRequest{Name: "lab-1"}},
		{[]string{"remove", "--tree", "--force", "lab-1"}, wire.RemoveRequest{Name: "lab-1", Force: true, Tree: true}},
	} {
		asked := make(chan wire.RemoveRequest, 1)
		sock := removeService(t, wire.RemoveReply{Forks: []string{"lab-1-1", "lab-1"}}, asked)
		if out, err := runForks(t, sock, c.args...); err != nil || out != "fork: removed lab-1-1\nfork: removed lab-1\n" {
			t.Errorf("forks %q = %q, %v, want both forks printed", c.args, out, err)
		}
		select {
		case got := <-asked:
			if got != c.want {
				t.Errorf("forks %q asked %+v, want %+v", c.args, got, c.want)
			}
		default:
			t.Errorf("forks %q sent the service no request", c.args)
		}
	}
}

// A refusal leaves with the service's code and words: 3 for a fork with work, 4 for one that runs
// a command.
func TestForksRemoveExitsWithTheRefusalsCode(t *testing.T) {
	t.Parallel()
	for _, f := range []wire.Fail{
		{Code: "guarded", Exit: 3, Message: "lab-1 holds work in /src"},
		{Code: "busy", Exit: 4, Message: "lab-1 runs 1 commands"},
	} {
		_, err := runForks(t, forkServer(t, wire.TypeFail, f), "remove", "lab-1")
		if exitOf(err) != f.Exit || !strings.Contains(err.Error(), f.Message) {
			t.Errorf("forks remove = %v, want exit %d with %q", err, f.Exit, f.Message)
		}
	}
	if _, err := runForks(t, t.TempDir()+"/fork.sock", "remove"); err == nil {
		t.Error("forks remove with no name went well, want a refusal")
	}
}

func TestForksReloadCheckExitsWhereAGuestHasNoListener(t *testing.T) {
	t.Parallel()
	sock := forkServer(t, wire.TypeReply, reply(t, wire.ReloadReply{Missing: []string{"lab"}}))
	_, err := runForks(t, sock, "reload", "--check")
	var st engine.ExitStatus
	if !errors.As(err, &st) || st.Code != 1 || !strings.Contains(err.Error(), "lab") {
		t.Errorf("err = %v, want exit 1 that names lab", err)
	}
	sock = forkServer(t, wire.TypeReply, reply(t, wire.ReloadReply{Listeners: []string{"lab"}}))
	if out, err := runForks(t, sock, "reload"); err != nil || !strings.Contains(out, "listens") {
		t.Errorf("reload = %q, %v", out, err)
	}
}

// The unit's check fails where a fork's device is out of line, as a host run's edit of a guest
// leaves. The run then reloads, and the service mends it.
func TestForksReloadCheckExitsWhereADeviceIsOutOfLine(t *testing.T) {
	t.Parallel()
	sock := forkServer(t, wire.TypeReply, reply(t, wire.ReloadReply{Drift: []string{"lab lacks fork-7"}}))
	_, err := runForks(t, sock, "reload", "--check")
	var st engine.ExitStatus
	if !errors.As(err, &st) || st.Code != 1 || !strings.Contains(err.Error(), "lab lacks fork-7") {
		t.Errorf("err = %v, want exit 1 that names the device", err)
	}
}

// The unit's check fails where the service holds other bounds or addresses than the file's. A
// changed WS_FORKS, WS_FORKS_SEMAPHORES, bridge or guest's address reaches the service by the
// unit's run. The default guests, main and review, reserve .10 and .11, and review runs the rounds.
func TestForksReloadCheckExitsWhereTheLimitsDiffer(t *testing.T) {
	t.Parallel()
	same := daemon.Limits{Running: 32, Total: 1024, Depth: 3, Idle: time.Hour, Keep: 14 * 24 * time.Hour,
		Bridge:   netip.MustParsePrefix("10.99.0.1/21"),
		Reserved: []netip.Addr{netip.MustParseAddr("10.99.0.10"), netip.MustParseAddr("10.99.0.11")},
		Review:   daemon.Review{Guest: "review", Parallel: 5}}.Wire()
	other, bridge, reserved, sems := same, same, same, same
	other.Running = 4
	bridge.Bridge = "10.99.72.1/21"
	reserved.Reserved = []string{"10.99.0.10"}
	sems.Semaphores = map[string]int{"itest": 1}
	for _, tc := range []struct {
		limits wire.Limits
		want   bool
	}{{same, false}, {other, true}, {bridge, true}, {reserved, true}, {sems, true}} {
		sock := forkServer(t, wire.TypeReply, reply(t, wire.ReloadReply{Limits: tc.limits, Listeners: []string{"lab"}}))
		_, err := runForks(t, sock, "reload", "--check")
		if (err != nil) != tc.want {
			t.Errorf("limits %+v: err = %v, want a failure: %v", tc.limits, err, tc.want)
		}
	}
}

// The service tells systemd READY=1 at the socket that NOTIFY_SOCKET names, and nothing where it
// names none.
func TestNotifyReadySendsReadyToTheSocket(t *testing.T) {
	dir, err := os.MkdirTemp("", "fk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "notify")
	conn, err := net.ListenPacket("unixgram", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	var logged []string
	log := func(line string) { logged = append(logged, line) }
	t.Setenv("NOTIFY_SOCKET", path)
	notifyReady(log)
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 64)
	n, _, err := conn.ReadFrom(buf)
	if err != nil || string(buf[:n]) != "READY=1" {
		t.Errorf("read %q, %v, want READY=1", buf[:n], err)
	}
	t.Setenv("NOTIFY_SOCKET", "")
	notifyReady(log)
	if len(logged) != 0 {
		t.Errorf("logged %q, want nothing", logged)
	}
}
