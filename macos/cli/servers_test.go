package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/macos/internal/tscli/tsclitest"
	"github.com/zadykian/ws/macos/values"
)

// tailnetLine is the app's command line for the status, as the test machine keys it.
var tailnetLine = tsclitest.Line("status", "--json")

// nodesOf is the status that the app prints for nodes of ws hosts: the name, whether the node is
// online, and its direct path, empty where none is in use. Each is at 100.64.0.7.
func nodesOf(nodes ...tailnet.Peer) []byte {
	s := tailnet.Status{BackendState: tailnet.Running, Peer: map[string]tailnet.Peer{}}
	for _, n := range nodes {
		n.Tags, n.TailscaleIPs = []string{tailnet.HostTag}, []string{"100.64.0.7"}
		s.Peer[n.HostName] = n
	}
	return tsclitest.StatusJSON(s)
}

// serversFixture is ws on the LAN with a direct node, whose names resolve, and lab in the cloud
// with neither.
func serversFixture() (*effecttest.Machine, func(...string) (int, string, string)) {
	p := withEnv(fakeProcess(), map[string]string{"WS_SERVERS": "/e/servers"})
	m := p.Machine.(*effecttest.Machine)
	m.Files["/e/servers/ws/values.yml"] = []byte(values.Text("WS_SLOT", "0"))
	m.Files["/e/servers/lab/values.yml"] = []byte(values.Text(
		"WS_TARGET", "cloud",
		"WS_SLOT", "1",
		"WS_REMOTE", "192.0.2.9",
		"WS_REMOTE_SSH_PORT", "22",
	))
	withServerDirs(m)
	m.Results[tailnetLine] = effecttest.Result{Out: nodesOf(
		tailnet.Peer{HostName: "ws", Online: true, CurAddr: "198.51.100.7:41641"})}
	m.Results["dscacheutil -q host -a name ws.internal"] = effecttest.Result{Out: []byte("name: ws.internal\nip_address: 10.99.0.1\n\n")}
	return m, func(args ...string) (int, string, string) {
		return runWs(p, append([]string{"macos", "servers", "list"}, args...)...)
	}
}

func TestServersListsEachServerWithItsTailnetLink(t *testing.T) {
	t.Parallel()
	_, run := serversFixture()
	status, stdout, stderr := run()
	want := "NAME  TARGET  SLOT  TAILNET  NAMES\n" +
		"lab   cloud   1     offline  none\n" +
		"ws    lan     0     direct   10.99.0.1\n"
	if status != 0 || stdout != want || stderr != "" {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 0, %q", status, stdout, stderr, want)
	}
}

func TestServersReadsTheTailnetOnce(t *testing.T) {
	t.Parallel()
	m, run := serversFixture()
	run()
	var reads int
	for _, c := range m.Calls {
		if strings.Contains(c, "status --json") {
			reads++
		}
	}
	if reads != 1 {
		t.Errorf("servers read the tailnet %d times in %q, want once for both rows", reads, m.Calls)
	}
}

func TestServersShowsARelayedAndAnOfflineNode(t *testing.T) {
	t.Parallel()
	m, run := serversFixture()
	m.Results[tailnetLine] = effecttest.Result{Out: nodesOf(
		tailnet.Peer{HostName: "ws", Online: true}, tailnet.Peer{HostName: "lab"})}
	if _, stdout, _ := run(); !strings.Contains(stdout, "ws    lan     0     relayed  10.99.0.1\n") || !strings.Contains(stdout, "lab   cloud   1     offline  none\n") {
		t.Errorf("stdout = %q, want ws relayed and lab offline", stdout)
	}
}

func TestServersShowsOfflineWhereTheAppCannotSay(t *testing.T) {
	t.Parallel()
	m, run := serversFixture()
	m.Results[tailnetLine] = effecttest.Result{Err: errors.New("exit status 1")}
	if status, stdout, _ := run(); status != 0 || strings.Contains(stdout, "direct") || strings.Count(stdout, "offline") != 2 {
		t.Errorf("status = %d, stdout = %q, want both offline", status, stdout)
	}
}

// A VM's app has no extension allowed, so its command line would give no answer for its whole
// deadline.
func TestServersOnAVMReadNoTailnetAndShowEachOffline(t *testing.T) {
	t.Parallel()
	m, run := serversFixture()
	m.Results["sysctl -n kern.hv_vmm_present"] = effecttest.Result{Out: []byte("1\n")}
	status, stdout, _ := run()
	if status != 0 || strings.Count(stdout, "offline  -\n") != 2 || slices.Contains(m.Calls, "run "+tailnetLine) ||
		slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, "dscacheutil") }) {
		t.Errorf("status = %d, stdout = %q, calls %q; want both offline with no names, and no run of the app", status, stdout, m.Calls)
	}
}

func TestServersRefusesAServerFlag(t *testing.T) {
	t.Parallel()
	_, run := serversFixture()
	status, stdout, stderr := run("--server", "ws")
	if want := "ws macos servers list: servers list takes no --server\n"; status != 1 || stdout != "" || stderr != want {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 1, %q", status, stdout, stderr, want)
	}
}

func TestServersNamesTheFileItRefuses(t *testing.T) {
	t.Parallel()
	m, run := serversFixture()
	m.Files["/e/servers/lab/values.yml"] = []byte(values.Text("WS_TARGET", "moon"))
	status, stdout, stderr := run()
	if status != 1 || !strings.Contains(stdout, "lab   -       -     offline  none\n") || !strings.Contains(stdout, "ws    lan     0     direct") {
		t.Errorf("status = %d, stdout = %q; want 1 with every row, lab as -", status, stdout)
	}
	if !strings.Contains(stderr, "/e/servers/lab/values.yml") || !strings.Contains(stderr, "WS_TARGET") {
		t.Errorf("stderr = %q, want lab's errors", stderr)
	}
}

func TestServersWithNoneSaysHowToAddOne(t *testing.T) {
	t.Parallel()
	p := withEnv(fakeProcess(), map[string]string{"WS_SERVERS": "/e/servers"})
	status, _, stderr := runWs(p, "macos", "servers", "list")
	if status != 1 || !strings.Contains(stderr, "no server in /e/servers: add one by ws macos servers add NAME") {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
}

// A bad name in servers/ is refused with no row.
func TestServersRefusesABadNameAlone(t *testing.T) {
	t.Parallel()
	m, run := serversFixture()
	m.Files["/e/servers/Lab/values.yml"] = []byte(values.Text("WS_SLOT", "2"))
	withServerDirs(m)
	status, stdout, stderr := run()
	if status != 1 || stdout != "" || strings.Count(stderr, "not a server's name") != 1 {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 1 and the name's refusal alone", status, stdout, stderr)
	}
}
