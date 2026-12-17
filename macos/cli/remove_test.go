package cli

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/values"
)

// rmMachine takes the files of a directory that rm -rf removes, which effecttest's Run only records.
type rmMachine struct{ *effecttest.Machine }

func (m rmMachine) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := m.Machine.Run(ctx, name, args...)
	m.take(name, args, err)
	return out, err
}

func (m rmMachine) RunRoot(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := m.Machine.RunRoot(ctx, name, args...)
	m.take(name, args, err)
	return out, err
}

func (m rmMachine) take(name string, args []string, err error) {
	if name == "rm" && err == nil && len(args) == 2 {
		for f := range m.Files {
			if strings.HasPrefix(f, args[1]+"/") {
				delete(m.Files, f)
			}
		}
		delete(m.Dirs, args[1])
	}
}

// removeFixture is ws and the host lab on a Mac, whose known_hosts holds both, with the commands that
// a removal of lab runs. lab answers with its hostname, ws-a. The Mac has no fnox key file, as where init
// never ran.
func removeFixture() (enginecli.Env, *effecttest.Machine) {
	m := effecttest.NewMachine()
	oneServer(m)
	m.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text("WS_SLOT", "1"))
	m.Dirs["/etc/ws/servers/lab"] = 0o755
	m.Files["/h/.ssh/known_hosts"] = []byte("host.ws ssh-ed25519 AAAA\nhost.lab ssh-ed25519 BBBB\n")
	m.Dirs["/Applications/Zed.app"] = 0o755
	m.Files["/h/Library/Fonts/JetBrainsMonoNerdFontMono-Regular.ttf"] = []byte("f")
	m.Results["mktemp -d"] = effecttest.Result{Out: []byte("/tmp/x\n")}
	m.Results["rm -rf /tmp/x"] = effecttest.Result{}
	for _, file := range []string{"new", "whole"} {
		m.Results["ssh -T -G -F /tmp/x/"+file+" ws"] = effecttest.Result{}
	}
	m.Results[removeHostnameLine] = effecttest.Result{Out: []byte("ws-a\n")}
	for _, line := range []string{"rm -rf /etc/ws/servers/lab", "ssh-keygen -R host.lab", "ssh-keygen -R main.lab",
		"ssh-keygen -R review.lab"} {
		m.Results[line] = effecttest.Result{}
	}
	p := withEnv(fakeProcess(), map[string]string{"HOME": "/h"})
	p.Machine = rmMachine{m}
	return p, m
}

// recordLine ends each removal of lab, as nothing deletes the public record of its host.
const recordLine = "By hand: where no host takes lab's hostname again, delete its public record, *.HOSTNAME, at Cloudflare, " +
	"once lab is off or its DNS token revoked: see ubuntu/roles/caddy/README.md#the-record\n"

// recordAlone reports whether stdout leaves the record by hand, last, and nothing else.
func recordAlone(stdout string) bool {
	return strings.HasSuffix(stdout, recordLine) && strings.Count(stdout, "By hand") == 1
}

func TestRemoveDeletesTheServersFilesAndItsHostKey(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if !strings.HasPrefix(stdout, "removed lab\n") {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want removed lab first", status, stdout, stderr)
	}
	for _, want := range []string{"root rm -rf /etc/ws/servers/lab", "run ssh-keygen -R host.lab"} {
		if !slices.Contains(m.Calls, want) {
			t.Errorf("calls %q lack %q", m.Calls, want)
		}
	}
	if slices.Contains(m.Calls, "root rm -rf /etc/ws/servers/ws") {
		t.Error("remove deleted ws's files too")
	}
}

// A new machine under the name offers other keys, so the guests' lines go with the host's. The
// default guests' go by name, hashed or not, and another guest's where it stands in plain text.
func TestRemoveDropsTheGuestsOfTheServerFromKnownHosts(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	m.Files["/h/.ssh/known_hosts"] = []byte("host.ws ssh-ed25519 AAAA\nhost.lab ssh-ed25519 BBBB\n" +
		"main.ws ssh-ed25519 CCCC\nmain.lab ssh-ed25519 DDDD\n|1|c2FsdA==|aGFzaA== ssh-ed25519 EEEE\n" +
		"[box.lab]:2222,10.0.0.9 ssh-ed25519 FFFF\n# old.lab ssh-ed25519 GGGG\n" +
		"@cert-authority *.lab ssh-ed25519 HHHH\nbox.lab.example ssh-ed25519 IIII\n")
	m.Results["ssh-keygen -R [box.lab]:2222"] = effecttest.Result{}
	m.Results["mise -C /opt/ws/macos bootstrap --yes"] = effecttest.Result{}
	if status, _, stderr := runWs(p, "macos", "servers", "remove", "lab"); status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
	var dropped []string
	for _, call := range m.Calls {
		if known, ok := strings.CutPrefix(call, "run ssh-keygen -R "); ok {
			dropped = append(dropped, known)
		}
	}
	if want := []string{"host.lab", "main.lab", "review.lab", "[box.lab]:2222"}; !slices.Equal(dropped, want) {
		t.Errorf("remove dropped %q from known_hosts, want %q", dropped, want)
	}
}

// TestRemoveKeepsTheServerWhereTheHostCannotBeForgotten checks that a failed ssh-keygen -R stops
// remove before it deletes the server's files, so that a second remove finds the server whole.
func TestRemoveKeepsTheServerWhereTheHostCannotBeForgotten(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	m.Results["ssh-keygen -R host.lab"] = effecttest.Result{Err: errors.New("exit 1")}
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status == 0 || !strings.Contains(stderr, "cannot drop host.lab from /h/.ssh/known_hosts") {
		t.Errorf("status = %d, stderr = %q; want the host's failure", status, stderr)
	}
	if strings.Contains(stdout, "removed") {
		t.Errorf("stdout = %q; want no removal", stdout)
	}
	if slices.Contains(m.Calls, "root rm -rf /etc/ws/servers/lab") {
		t.Error("remove deleted the server's directory before the host went")
	}
	if _, ok := m.Files["/etc/ws/servers/lab/values.yml"]; !ok {
		t.Error("the server's file is gone")
	}
}

func TestRemoveLeavesAKnownHostsThatIsALink(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	m.Links["/h/.ssh/known_hosts"] = "/d/known_hosts"
	m.Files["/d/known_hosts"] = []byte("host.lab ssh-ed25519 BBBB\n")
	_, stdout, _ := runWs(p, "macos", "servers", "remove", "lab")
	if want := "By hand: /h/.ssh/known_hosts is a link to /d/known_hosts: delete the lines of host.lab and of its " +
		"guests, GUEST.lab, there\nremoved lab\n"; !strings.HasPrefix(stdout, want) {
		t.Errorf("stdout = %q, want it to start with %q", stdout, want)
	}
	if slices.Contains(m.Calls, "run ssh-keygen -R host.lab") {
		t.Error("remove ran ssh-keygen over a link")
	}
}

func TestRemoveWithNoKnownHostsHasNoKeyToDrop(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	delete(m.Files, "/h/.ssh/known_hosts")
	if _, stdout, _ := runWs(p, "macos", "servers", "remove", "lab"); !strings.HasPrefix(stdout, "removed lab\n") {
		t.Errorf("stdout = %q; want removed lab", stdout)
	}
}

// TestRemoveRunsTheBootstrap checks that the bootstrap takes the rest of the server off, and that
// its failure says to run it again.
func TestRemoveRunsTheBootstrap(t *testing.T) {
	t.Parallel()
	p, _ := removeFixture()
	status, _, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if want := "mise -C /opt/ws/macos bootstrap: "; status != 1 || !strings.Contains(stderr, want) || !strings.Contains(stderr, "run it again to take lab's host off") {
		t.Errorf("status = %d, stderr = %q; want 1 and %q", status, stderr, want)
	}
	p, m := removeFixture()
	m.Results[bootstrapLine] = effecttest.Result{}
	if status, _, stderr := runWs(p, "macos", "servers", "remove", "lab"); status != 0 || !slices.Contains(m.Calls, "run mise -C /opt/ws/macos bootstrap --yes") {
		t.Errorf("status = %d, stderr = %q, calls %q; want 0, the bootstrap run", status, stderr, m.Calls)
	}
}

func TestRemoveRefusesWhereAServerThatStaysHasABadFile(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	m.Files["/etc/ws/servers/abc/values.yml"] = []byte(values.Text("WS_SLOT", "99"))
	m.Dirs["/etc/ws/servers/abc"] = 0o755
	status, _, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if want := ": fix its file, or ws macos servers remove abc"; status != 1 || !strings.Contains(stderr, "server abc: ") ||
		!strings.Contains(stderr, want) {
		t.Errorf("status = %d, stderr = %q; want 1 and %q", status, stderr, want)
	}
	for _, call := range m.Calls {
		if !slices.Contains([]string{"read", "readdir", "stat"}, strings.Fields(call)[0]) {
			t.Errorf("call %q ran before the refusal", call)
		}
	}
}

// TestRemoveHintsAtNoRemovalThatItRefuses checks that a server whose file is refused is named with
// the way out. Remove refuses another server while a file stays refused.
func TestRemoveHintsAtNoRemovalThatItRefuses(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	m.Files["/etc/ws/servers/ws/values.yml"] = []byte(values.Text("WS_SLOT", "99"))
	status, _, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if !strings.HasSuffix(strings.TrimSpace(stderr), ": fix its file, or ws macos servers remove ws") || status != 1 ||
		!strings.Contains(stderr, "server ws: ") {
		t.Errorf("status = %d, stderr = %q; want 1, ws's refusal and the hint to fix or remove it", status, stderr)
	}
}

func TestRemoveNamesTheFirstServerThatStaysAndIsRefused(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	for _, name := range []string{"abc", "def"} {
		m.Files["/etc/ws/servers/"+name+"/values.yml"] = []byte(values.Text("WS_SLOT", "99"))
		m.Dirs["/etc/ws/servers/"+name] = 0o755
	}
	status, _, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 1 || !strings.Contains(stderr, "server abc: ") || strings.Contains(stderr, "server def: ") {
		t.Errorf("status = %d, stderr = %q; want 1 and abc's refusal alone", status, stderr)
	}
}

func TestRemoveTakesAServerWhoseOwnFileIsRefused(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	m.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text("WS_SLOT", "99"))
	if _, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab"); !strings.HasPrefix(stdout, "removed lab\n") {
		t.Errorf("stdout = %q, stderr = %q; want removed lab", stdout, stderr)
	}
}

func TestRemoveRefusesABadNameInServers(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	m.Files["/etc/ws/servers/Abc/values.yml"] = []byte(values.Text("WS_SLOT", "2"))
	m.Dirs["/etc/ws/servers/Abc"] = 0o755
	status, _, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 1 || strings.Count(stderr, "not a server's name") != 1 || strings.Contains(stderr, "server ws") {
		t.Errorf("status = %d, stderr = %q; want 1 and one refusal of the name alone", status, stderr)
	}
}

// TestRemoveTakesAServerThatClashesWithOneThatStays checks that a clash with the gone server's file
// stops no removal, as remove is the way out of the clash.
func TestRemoveTakesAServerThatClashesWithOneThatStays(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	m.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text("WS_SLOT", "0"))
	if _, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab"); !strings.HasPrefix(stdout, "removed lab\n") {
		t.Errorf("stdout = %q, stderr = %q; want removed lab", stdout, stderr)
	}
}

func TestRemoveNamesTheCableOfTheGoneServer(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	m.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text(
		"WS_SLOT", "1",
		"WS_TARGET", "lan",
		"WS_CABLE_INTERFACE", "eth1",
		"WS_CABLE_SERVICE", "USB 10/100/1000 LAN",
	))
	_, stdout, _ := runWs(p, "macos", "servers", "remove", "lab")
	if want := "By hand: the cable's service USB 10/100/1000 LAN keeps 10.77.0.2"; !strings.Contains(stdout, want) {
		t.Errorf("stdout = %q; want it to hold %q", stdout, want)
	}
}
