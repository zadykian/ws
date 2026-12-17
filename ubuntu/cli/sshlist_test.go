package cli

import (
	"errors"
	"net"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// runList runs ws ubuntu ssh list with the host's agent at sock, never the machine's own path.
func runList(p enginecli.Env, sock string) (status int, stdout, stderr string) {
	ubuntu := enginecli.Group("ubuntu", "the commands for an Ubuntu machine", newSSHCmd(p, sock))
	return clitest.Run(p, []*cobra.Command{ubuntu}, "", "ubuntu", "ssh", "list")
}

// hostAgent serves an agent that holds the private keys on a socket of the test's own, and returns
// its path.
func hostAgent(t *testing.T, keys ...[]byte) string {
	ring := agent.NewKeyring()
	for _, private := range keys {
		raw, err := ssh.ParseRawPrivateKey(private)
		if err != nil {
			t.Fatal(err)
		}
		if err := ring.Add(agent.AddedKey{PrivateKey: raw}); err != nil {
			t.Fatal(err)
		}
	}
	sock := filepath.Join(t.TempDir(), "agent.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if errors.Is(err, net.ErrClosed) {
				return
			}
			if err == nil {
				_ = agent.ServeAgent(ring, conn)
				_ = conn.Close()
			}
		}
	}()
	return sock
}

// hostPub puts the .pub NAME alone in ~/.ssh, as the host pushes it, and returns its private key
// and its line.
func hostPub(t *testing.T, m *effecttest.Machine, name string) (private []byte, line string) {
	private, pub, err := newKey(name)
	if err != nil {
		t.Fatal(err)
	}
	m.Files[sshHome+name+".pub"] = pub
	return private, string(pub)
}

// A guest's ws-sign.pub alone, with no key file, is the host's key, which the host's agent serves.
func TestSSHListShowsAPubThatTheHostsAgentHoldsAsHost(t *testing.T) {
	t.Parallel()
	p, m := sshProcess()
	private, line := hostPub(t, m, "ws-sign")
	status, stdout, stderr := runList(p, hostAgent(t, private))
	if want := "ws-sign\tssh-ed25519\t" + fingerprintOf(t, line) + "\thost\n"; status != 0 || stdout != want || stderr != "" {
		t.Errorf("status = %d, stdout %q, stderr %q; want stdout %q", status, stdout, stderr, want)
	}
}

func TestSSHListMarksAPubThatTheHostsAgentLacksAsError(t *testing.T) {
	t.Parallel()
	p, m := sshProcess()
	hostPub(t, m, "ws-sign")
	other, _, err := newKey("other")
	if err != nil {
		t.Fatal(err)
	}
	sock := hostAgent(t, other)
	status, stdout, stderr := runList(p, sock)
	want := "ws ubuntu ssh list: ws-sign: no key ws-sign beside the .pub, nor in the host's agent at " + sock + "\n"
	if status != 1 || stdout != "ws-sign\t-\t-\terror\n" || stderr != want {
		t.Errorf("status = %d, stdout %q, stderr %q; want stderr %q", status, stdout, stderr, want)
	}
}

// A socket with no listener stands for an agent that does not answer, which the reason names.
func TestSSHListNamesAHostsAgentThatDoesNotAnswer(t *testing.T) {
	t.Parallel()
	p, m := sshProcess()
	hostPub(t, m, "ws-sign")
	sock := filepath.Join(t.TempDir(), "agent.sock")
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: sock, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	l.SetUnlinkOnClose(false)
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	status, stdout, stderr := runList(p, sock)
	head := "ws ubuntu ssh list: ws-sign: no key ws-sign beside the .pub, and the host's agent at " + sock + ": "
	if status != 1 || stdout != "ws-sign\t-\t-\terror\n" || !strings.HasPrefix(stderr, head) {
		t.Errorf("status = %d, stdout %q, stderr %q; want stderr from %q", status, stdout, stderr, head)
	}
}

func TestSSHListShowsEachKeyInATabSeparatedLine(t *testing.T) {
	t.Parallel()
	p, m := sshProcess()
	one := sshPair(t, m, "ws-auth")
	two := sshPair(t, m, "ws-sign")
	m.Files[sshHome+"authorized_keys"] = []byte("ssh-ed25519 AAAA other\n")
	status, stdout, stderr := runWs(p, "", "ubuntu", "ssh", "list")
	want := "ws-auth\tssh-ed25519\t" + fingerprintOf(t, one) + "\tfile\n" +
		"ws-sign\tssh-ed25519\t" + fingerprintOf(t, two) + "\tfile\n"
	if status != 0 || stdout != want || stderr != "" {
		t.Errorf("status = %d, stdout %q, stderr %q; want stdout %q", status, stdout, stderr, want)
	}
}

func TestSSHListOfNoKeysIsEmpty(t *testing.T) {
	t.Parallel()
	p, m := sshProcess()
	delete(m.Dirs, "/root/.ssh")
	for range 2 {
		if status, stdout, stderr := runWs(p, "", "ubuntu", "ssh", "list"); status != 0 || stdout != "" || stderr != "" {
			t.Errorf("status = %d, stdout %q, stderr %q", status, stdout, stderr)
		}
		m.Dirs["/root/.ssh"] = 0o700
	}
}

func TestSSHListSkipsAPubWhoseNameBreaksTheRule(t *testing.T) {
	t.Parallel()
	p, m := sshProcess()
	m.Files[sshHome+"seward.sock.pub"] = []byte("x\n")
	m.Files[sshHome+"a b.pub"] = []byte("x\n")
	m.Files[sshHome+".pub"] = []byte("x\n")
	if status, stdout, stderr := runWs(p, "", "ubuntu", "ssh", "list"); status != 0 || stdout != "" || stderr != "" {
		t.Errorf("status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}

func TestSSHListMarksAPubWithNoKeyAsErrorAndExitsOne(t *testing.T) {
	t.Parallel()
	p, m := sshProcess()
	m.Files[sshHome+"a.pub"] = []byte("ssh-ed25519 AAAA a\n")
	hostPub(t, m, "c")
	one := sshPair(t, m, "b")
	status, stdout, stderr := runList(p, filepath.Join(t.TempDir(), "agent.sock"))
	want := "a\t-\t-\terror\nb\tssh-ed25519\t" + fingerprintOf(t, one) + "\tfile\nc\t-\t-\terror\n"
	if status != 1 || stdout != want || stderr != "ws ubuntu ssh list: a: no key a beside the .pub\nws ubuntu ssh list: c: no key c beside the .pub\n" {
		t.Errorf("status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}

func TestSSHListMarksAnUnreadableKeyAsError(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(*testing.T, *effecttest.Machine){
		"a pub that holds no key":    func(_ *testing.T, m *effecttest.Machine) { m.Files[sshHome+"k.pub"] = []byte("junk\n") },
		"a key of no OpenSSH format": func(_ *testing.T, m *effecttest.Machine) { m.Files[sshHome+"k"] = []byte("junk\n") },
		"a link at the key":          func(_ *testing.T, m *effecttest.Machine) { m.Links[sshHome+"k"] = "/etc/ssh/ssh_host_ed25519_key" },
		"a directory in place of a pub": func(_ *testing.T, m *effecttest.Machine) {
			delete(m.Files, sshHome+"k.pub")
			m.Dirs[sshHome+"k.pub"] = 0o700
		},
	} {
		p, m := sshProcess()
		sshPair(t, m, "k")
		set(t, m)
		status, stdout, stderr := runWs(p, "", "ubuntu", "ssh", "list")
		if status != 1 || stdout != "k\t-\t-\terror\n" || !strings.HasPrefix(stderr, "ws ubuntu ssh list: k: ") || strings.Contains(stderr, "PRIVATE") {
			t.Errorf("%s: status = %d, stdout %q, stderr %q", name, status, stdout, stderr)
		}
	}
}

func TestSSHListRefusesALinkAtTheDirectory(t *testing.T) {
	t.Parallel()
	p, m := sshProcess()
	m.Links["/root/.ssh"] = "/etc/ssh"
	status, stdout, stderr := runWs(p, "", "ubuntu", "ssh", "list")
	if status != 1 || stdout != "" || !strings.Contains(stderr, "is a link") {
		t.Errorf("status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}
