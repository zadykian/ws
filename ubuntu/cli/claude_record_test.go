package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/claude"
)

// A hook that fails or finds a bad input must not break claude's session, and its stdout goes to
// the model: record prints on stderr alone and exits 0.
func TestClaudeRecordExitsZeroOnAFault(t *testing.T) {
	t.Parallel()
	p, m := valuesProcess("---\n")
	m.Files[handles.ForkMark] = []byte("ci-3\n")
	status, stdout, stderr := runWs(p, "not json", "ubuntu", "guest", "claude", "record")
	if status != 0 || stdout != "" || !strings.Contains(stderr, "claude record:") {
		t.Errorf("status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
	// claude sets CLAUDE_PROJECT_DIR to the folder it started in, which the record names.
	p = clitest.WithEnv(p, map[string]string{"CLAUDE_PROJECT_DIR": "/root/p"})
	good := `{"session_id":"0b1c2d3e-4f50-4a6b-8c7d-9e0f1a2b3c4d","cwd":"/root/p/sub"}`
	status, stdout, stderr = runWs(p, good, "ubuntu", "guest", "claude", "record")
	var records []string
	for path, data := range m.Files {
		if strings.HasPrefix(path, claude.SessionsDir+"/") {
			records = append(records, string(data))
		}
	}
	want := `{"fork":"ci-3","dir":"/root/p","id":"0b1c2d3e-4f50-4a6b-8c7d-9e0f1a2b3c4d"}` + "\n"
	if status != 0 || stdout != "" || stderr != "" || len(records) != 1 || records[0] != want {
		t.Errorf("status = %d, stdout %q, stderr %q, records %q", status, stdout, stderr, records)
	}
}
