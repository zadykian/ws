package git_test

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
)

// startAgent runs OpenSSH's ssh-agent on a socket of the test's own until the test ends, and
// returns the socket's path once the agent listens.
func startAgent(t *testing.T, dir string) string {
	sock := filepath.Join(dir, "agent.sock")
	cmd := exec.CommandContext(t.Context(), "ssh-agent", "-D", "-a", sock) //nolint:gosec // the test's own socket
	cmd.Env = []string{}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(sock); err == nil {
			return sock
		} else if !errors.Is(err, fs.ErrNotExist) || time.Now().After(deadline) {
			t.Fatalf("ssh-agent's socket %s: %v", sock, err)
		}
	}
}

// run runs a command with env alone, and fails the test where it fails.
func run(t *testing.T, env []string, name string, args ...string) {
	cmd := exec.CommandContext(t.Context(), name, args...) //nolint:gosec // the test's own commands
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %q: %v\n%s", name, args, err, out)
	}
}

// A guest holds no private key: the host's agent does. git signs through the role's script, from
// an environment that names no agent, and the signature verifies against the .pub.
func TestTheScriptSignsByTheAgentWithNoKeyFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sock := startAgent(t, dir)
	key := filepath.Join(dir, "sign")
	run(t, []string{}, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "lab", "-f", key)
	run(t, []string{"SSH_AUTH_SOCK=" + sock}, "ssh-add", "-q", key)
	if err := os.Remove(key); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile("files/agent-ssh-keygen")
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "agent-ssh-keygen")
	effecttest.WriteProgram(t, script, strings.ReplaceAll(string(text), handles.SSHAgent.Socket, sock))
	public, err := os.ReadFile(key + ".pub") //nolint:gosec // G304: the .pub that the test's ssh-keygen made
	if err != nil {
		t.Fatal(err)
	}
	signers := filepath.Join(dir, "allowed_signers")
	if err := os.WriteFile(signers, []byte("me@zadykian.dev "+string(public)), 0o600); err != nil { //nolint:gosec // G703: a file of the test's own directory
		t.Fatal(err)
	}
	r := newGitRepo(t)
	signing := []string{"-c", "commit.gpgsign=true", "-c", "user.signingkey=" + key + ".pub",
		"-c", "gpg.ssh.program=" + script, "-c", "gpg.ssh.allowedSignersFile=" + signers}
	for _, e := range r.env {
		if strings.HasPrefix(e, "SSH_AUTH_SOCK=") {
			t.Fatalf("git's environment names an agent: %q", r.env)
		}
	}
	r.git(append(signing, "commit", "-q", "--allow-empty", "-m", "signed")...)
	r.git(append(signing, "verify-commit", "HEAD")...)
}

// A commit under the rendered config has the App's bot as author and the maintainer as committer,
// whom GitHub verifies.
func TestACommitHasTheBotAsAuthorAndTheMaintainerAsCommitter(t *testing.T) {
	t.Parallel()
	r := newGitRepo(t)
	r.git("commit", "-q", "--allow-empty", "-m", "identity")
	got := r.git("log", "-1", "--format=%an <%ae>|%cn <%ce>")
	if want := "ws-author[bot] <366059182+ws-author[bot]@users.noreply.github.com>|zadykian <me@zadykian.dev>\n"; got != want {
		t.Errorf("author|committer = %q, want %q", got, want)
	}
}
