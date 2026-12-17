package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/claude"
)

const sessionID = "0b1c2d3e-4f50-4a6b-8c7d-9e0f1a2b3c4d"

// forkOf makes a fork ci-3 whose hook has recorded sessionID for dir, with its transcript.
func forkOf(t *testing.T, dir string) *effecttest.Machine {
	t.Helper()
	m := effecttest.NewMachine()
	m.Files[handles.ForkMark] = []byte("ci-3\n")
	hook := `{"session_id":"` + sessionID + `","cwd":"` + dir + `"}`
	if err := claude.Record(m, strings.NewReader(hook), dir); err != nil {
		t.Fatal(err)
	}
	m.Dirs["/root/.claude/projects"] = 0o700
	m.Dirs["/root/.claude/projects/-p"] = 0o700
	m.Files["/root/.claude/projects/-p/"+sessionID+".jsonl"] = []byte("{}\n")
	return m
}

// tempDir returns a temporary directory by its physical path, which the command looks up: macOS's
// temporary directory sits below a link.
func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// session replaces ws by claude, the pty and the exit code claude's, with the record's id before
// the arguments after --.
func TestClaudeSessionExecsClaude(t *testing.T) {
	t.Parallel()
	dir := tempDir(t)
	m := forkOf(t, dir)
	p := clitest.WithEnv(clitest.Env(), map[string]string{"PATH": "/usr/bin"})
	p.Machine, p.Pwd = m, dir
	status, stdout, stderr := runWs(p, "", "ubuntu", "guest", "claude", "session", "--", "-x")
	if status != 0 || stdout != "" || stderr != "" {
		t.Fatalf("status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
	if want := "exec /root/.local/bin/claude --resume " + sessionID + " -x"; lastCall(m) != want {
		t.Errorf("call %q, want %q", lastCall(m), want)
	}
	if len(m.ExecEnv) != 1 || !slices.Equal(m.ExecEnv[0], []string{"REX_AUTOSTART=0"}) {
		t.Errorf("env %q", m.ExecEnv)
	}
}

// claude's own directory is the physical path, so a link to it finds the record of the directory.
func TestClaudeSessionFollowsALinkToTheDirectory(t *testing.T) {
	t.Parallel()
	dir := tempDir(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	m := forkOf(t, dir)
	p := clitest.Env()
	p.Machine, p.Pwd = m, link
	if status, _, stderr := runWs(p, "", "ubuntu", "guest", "claude", "session"); status != 0 || stderr != "" {
		t.Fatalf("status = %d, stderr %q", status, stderr)
	}
	if got := lastCall(m); !strings.Contains(got, "--resume "+sessionID) {
		t.Errorf("call %q", got)
	}
}

// A transcript that is gone says so on stderr, and claude starts anew.
func TestClaudeSessionSaysATranscriptIsGone(t *testing.T) {
	t.Parallel()
	dir := tempDir(t)
	m := forkOf(t, dir)
	delete(m.Files, "/root/.claude/projects/-p/"+sessionID+".jsonl")
	p := clitest.Env()
	p.Machine, p.Pwd = m, dir
	status, _, stderr := runWs(p, "", "ubuntu", "guest", "claude", "session")
	if status != 0 || !strings.Contains(stderr, "is gone") || lastCall(m) != "exec /root/.local/bin/claude" {
		t.Errorf("status = %d, stderr %q, calls %q", status, stderr, lastCall(m))
	}
}

// lastCall returns the last call of the machine.
func lastCall(m *effecttest.Machine) string { return m.Calls[len(m.Calls)-1] }
