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

// removeFixture is srv and the host lab on a Mac, whose known_hosts holds both, with the commands
// that a removal of lab runs. lab answers with its hostname, ws-a. The Mac has no fnox key file, as
// where init never ran.
func removeFixture() (enginecli.Env, *effecttest.Machine) {
	m := effecttest.NewMachine()
	oneServer(m)
	m.Files["/etc/ws/servers/lab/values.yml"] = []byte(slotted("1"))
	m.Dirs["/etc/ws/servers/lab"] = 0o755
	m.Files["/h/.ssh/known_hosts"] = []byte("host.srv ssh-ed25519 AAAA\nhost.lab ssh-ed25519 BBBB\n")
	m.Dirs["/Applications/Zed.app"] = 0o755
	m.Files["/h/Library/Fonts/JetBrainsMonoNerdFontMono-Regular.ttf"] = []byte("f")
	m.Results["mktemp -d"] = effecttest.Result{Out: []byte("/tmp/x\n")}
	m.Results["rm -rf /tmp/x"] = effecttest.Result{}
	for _, file := range []string{"new", "whole"} {
		m.Results["ssh -T -G -F /tmp/x/"+file+" srv"] = effecttest.Result{}
	}
	m.Results[removeHostnameLine] = effecttest.Result{Out: []byte("ws-a\n")}
	m.Results["rm -rf /etc/ws/servers/lab"] = effecttest.Result{}
	holdsAlone(m, "host.lab")
	p := withEnv(fakeProcess(), map[string]string{"HOME": "/h"})
	p.Machine = rmMachine{m}
	return p, m
}

// findLine is the command that looks for known in known_hosts, and dropLine the one that takes its
// lines out.
func findLine(known string) string { return "ssh-keygen -F " + known + " -f " + knownHosts }
func dropLine(known string) string { return "ssh-keygen -R " + known + " -f " + knownHosts }

// holdsAlone has ssh-keygen find and drop each of held in known_hosts, and find no other name of lab's
// host and its default guests.
func holdsAlone(m *effecttest.Machine, held ...string) {
	for _, known := range []string{"host.lab", "main.lab", "review.lab"} {
		if !slices.Contains(held, known) {
			m.Results[findLine(known)] = effecttest.Result{Err: effecttest.ExitError(1)}
			continue
		}
		m.Results[findLine(known)] = effecttest.Result{Out: []byte("# Host " + known + " found: line 2\n" + known + " " + labKey + "\n")}
		m.Results[dropLine(known)] = effecttest.Result{}
	}
}

// recordLine ends each removal of lab, as ws deletes neither its host's node nor its public record.
const recordLine = "By hand: once lab is off, delete its node on the Machines page of Tailscale's console and, " +
	"where no host takes the name again, its public record *.lab at Cloudflare: " +
	"see ubuntu/roles/caddy/README.md#the-record\n"

// recordAlone reports whether stdout leaves the node and the record by hand, last, and nothing else.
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
	for _, want := range []string{"root rm -rf /etc/ws/servers/lab", "run " + dropLine("host.lab")} {
		if !slices.Contains(m.Calls, want) {
			t.Errorf("calls %q lack %q", m.Calls, want)
		}
	}
	if slices.Contains(m.Calls, "root rm -rf /etc/ws/servers/srv") {
		t.Error("remove deleted srv's files too")
	}
}

// TestRemoveKeepsTheServerWhereTheHostCannotBeForgotten checks that a failed ssh-keygen -R stops
// remove before it deletes the server's files, so that a second remove finds the server whole.
func TestRemoveKeepsTheServerWhereTheHostCannotBeForgotten(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	m.Results[dropLine("host.lab")] = effecttest.Result{Err: errors.New("exit 1")}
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
		"guests, GUEST.lab, there\n" + recordLine; !strings.HasPrefix(stdout, "removed lab\n") || !strings.HasSuffix(stdout, want) {
		t.Errorf("stdout = %q, want removed lab first and %q last", stdout, want)
	}
	if slices.Contains(m.Calls, "run "+dropLine("host.lab")) {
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

// TestRemoveRunsTheBootstrap checks that the bootstrap takes the rest of the server off. Its failure
// names ws macos setup, as a second remove finds no lab, and keeps the lines by hand.
func TestRemoveRunsTheBootstrap(t *testing.T) {
	t.Parallel()
	p, _ := removeFixture()
	status, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if !strings.HasSuffix(stdout, recordLine) {
		t.Errorf("stdout = %q; want it to end with %q", stdout, recordLine)
	}
	if want := "mise -C /opt/ws/macos bootstrap: "; status != 1 || !strings.Contains(stderr, want) || !strings.Contains(stderr, "run ws macos setup, which takes lab's host off") {
		t.Errorf("status = %d, stderr = %q; want 1 and %q", status, stderr, want)
	}
	p, m := removeFixture()
	m.Results[bootstrapLine] = effecttest.Result{}
	if status, _, stderr := runWs(p, "macos", "servers", "remove", "lab"); status != 0 || !slices.Contains(m.Calls, "run "+bootstrapLine) {
		t.Errorf("status = %d, stderr = %q, calls %q; want 0, the bootstrap run", status, stderr, m.Calls)
	}
}

func TestRemoveRefusesWhereAServerThatStaysHasABadFile(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	m.Files["/etc/ws/servers/db/values.yml"] = []byte(values.Text("WS_SLOT", "99"))
	m.Dirs["/etc/ws/servers/db"] = 0o755
	status, _, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if want := ": fix its file, or ws macos servers remove db"; status != 1 || !strings.Contains(stderr, "server db: ") ||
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
	m.Files["/etc/ws/servers/srv/values.yml"] = []byte(values.Text("WS_SLOT", "99"))
	status, _, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if !strings.HasSuffix(strings.TrimSpace(stderr), ": fix its file, or ws macos servers remove srv") || status != 1 ||
		!strings.Contains(stderr, "server srv: ") {
		t.Errorf("status = %d, stderr = %q; want 1, srv's refusal and the hint to fix or remove it", status, stderr)
	}
	// With lab's own file bad too, remove srv is refused for lab's.
	m.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text("WS_SLOT", "99"))
	status, _, stderr = runWs(p, "macos", "servers", "remove", "lab")
	if status != 1 || !strings.Contains(stderr, "server srv: ") || strings.Contains(stderr, "or ws macos servers remove") {
		t.Errorf("status = %d, stderr = %q; want 1, srv's refusal and no removal named", status, stderr)
	}
}

func TestRemoveNamesEachServerThatStaysAndIsRefused(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	for _, name := range []string{"db", "def"} {
		m.Files["/etc/ws/servers/"+name+"/values.yml"] = []byte(values.Text("WS_SLOT", "99"))
		m.Dirs["/etc/ws/servers/"+name] = 0o755
	}
	status, _, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 1 || !strings.Contains(stderr, "server db: ") || !strings.Contains(stderr, "server def: ") ||
		strings.Contains(stderr, "server srv: ") || strings.Contains(stderr, "or ws macos servers remove") {
		t.Errorf("status = %d, stderr = %q; want 1, the refusals of db and def alone and no removal named", status, stderr)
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
	m.Files["/etc/ws/servers/Abc/values.yml"] = []byte(slotted("2"))
	m.Dirs["/etc/ws/servers/Abc"] = 0o755
	status, _, stderr := runWs(p, "macos", "servers", "remove", "lab")
	if status != 1 || strings.Count(stderr, "not a server's name") != 1 || strings.Contains(stderr, "server srv") {
		t.Errorf("status = %d, stderr = %q; want 1 and one refusal of the name alone", status, stderr)
	}
}

// TestRemoveTakesAServerThatClashesWithOneThatStays checks that a clash with the gone server's file
// stops no removal, as remove is the way out of the clash.
func TestRemoveTakesAServerThatClashesWithOneThatStays(t *testing.T) {
	t.Parallel()
	p, m := removeFixture()
	m.Files["/etc/ws/servers/lab/values.yml"] = []byte(slotted("0"))
	if _, stdout, stderr := runWs(p, "macos", "servers", "remove", "lab"); !strings.HasPrefix(stdout, "removed lab\n") {
		t.Errorf("stdout = %q, stderr = %q; want removed lab", stdout, stderr)
	}
}
