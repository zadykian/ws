package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/values"
)

// tailnetLine is the app's command line for the status, as the test machine keys it.
const tailnetLine = "env TAILSCALE_BE_CLI=1 /Applications/Tailscale.app/Contents/MacOS/Tailscale status --json"

// node is the status line of one tagged node, with the extra JSON of its link.
func node(name, online, link string) string {
	return `"` + name + `":{"HostName":"` + name + `","Tags":["tag:ws-host"],"Online":` + online +
		`,"TailscaleIPs":["100.64.0.7"]` + link + "}"
}

// serversFixture is ws on the LAN with a direct node, and lab in the cloud with none.
func serversFixture() (*effecttest.Machine, func(...string) (int, string, string)) {
	p := withEnv(fakeProcess(), map[string]string{"WS_VALUES": "/e"})
	m := p.Machine.(*effecttest.Machine)
	m.Files["/e/servers/ws/values.yml"] = []byte(values.Text("WS_SLOT", "0"))
	m.Files["/e/servers/lab/values.yml"] = []byte(values.Text(
		"WS_TARGET", "cloud",
		"WS_SLOT", "1",
		"WS_REMOTE", "192.0.2.9",
		"WS_REMOTE_PORT", "22",
	))
	withServerDirs(m)
	m.Results[tailnetLine] = effecttest.Result{Out: []byte(`{"Peer":{` +
		node("ws", "true", `,"CurAddr":"198.51.100.7:41641"`) + "}}")}
	return m, func(args ...string) (int, string, string) {
		return runWs(p, append([]string{"macos", "servers"}, args...)...)
	}
}

func TestServersListsEachServerWithItsTailnetLink(t *testing.T) {
	_, run := serversFixture()
	status, stdout, stderr := run()
	want := "NAME  TARGET  SLOT  TAILNET\n" +
		"lab   cloud   1     offline\n" +
		"ws    lan     0     direct\n"
	if status != 0 || stdout != want || stderr != "" {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 0, %q", status, stdout, stderr, want)
	}
}

func TestServersReadsTheTailnetOnce(t *testing.T) {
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
	m, run := serversFixture()
	m.Results[tailnetLine] = effecttest.Result{Out: []byte(`{"Peer":{` +
		node("ws", "true", `,"Relay":"fra"`) + "," + node("lab", "false", "") + "}}")}
	if _, stdout, _ := run(); !strings.Contains(stdout, "ws    lan     0     relayed\n") || !strings.Contains(stdout, "lab   cloud   1     offline\n") {
		t.Errorf("stdout = %q, want ws relayed and lab offline", stdout)
	}
}

func TestServersShowsOfflineWhereTheAppCannotSay(t *testing.T) {
	m, run := serversFixture()
	m.Results[tailnetLine] = effecttest.Result{Err: errors.New("exit status 1")}
	if status, stdout, _ := run(); status != 0 || strings.Contains(stdout, "direct") || strings.Count(stdout, "offline") != 2 {
		t.Errorf("status = %d, stdout = %q, want both offline", status, stdout)
	}
}

func TestServersRefusesAServerFlag(t *testing.T) {
	_, run := serversFixture()
	status, stdout, stderr := run("--server", "ws")
	if want := "ws macos servers: servers lists every server: leave out --server\n"; status != 1 || stdout != "" || stderr != want {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 1, %q", status, stdout, stderr, want)
	}
}

func TestServersNamesTheFileItRefuses(t *testing.T) {
	m, run := serversFixture()
	m.Files["/e/servers/lab/values.yml"] = []byte(values.Text("WS_TARGET", "moon"))
	status, stdout, stderr := run()
	if status != 1 || !strings.Contains(stdout, "lab   -       -     offline\n") || !strings.Contains(stdout, "ws    lan     0     direct") {
		t.Errorf("status = %d, stdout = %q; want 1 with every row, lab as -", status, stdout)
	}
	if !strings.Contains(stderr, "/e/servers/lab/values.yml") || !strings.Contains(stderr, "WS_TARGET") {
		t.Errorf("stderr = %q, want lab's errors", stderr)
	}
}

func TestServersWithNoneSaysHowToAddOne(t *testing.T) {
	p := withEnv(fakeProcess(), map[string]string{"WS_VALUES": "/e"})
	status, _, stderr := runWs(p, "macos", "servers")
	if status != 1 || !strings.Contains(stderr, "no server in /e/servers: write NAME/values.yml there, as macos/README.md says") {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
}

// TestServersRefusesABadNameAlone checks that a bad name in servers/ is refused with no row.
func TestServersRefusesABadNameAlone(t *testing.T) {
	m, run := serversFixture()
	m.Files["/e/servers/Lab/values.yml"] = []byte(values.Text("WS_SLOT", "2"))
	withServerDirs(m)
	status, stdout, stderr := run()
	if status != 1 || stdout != "" || strings.Count(stderr, "not a server's name") != 1 {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 1 and the name's refusal alone", status, stdout, stderr)
	}
}
