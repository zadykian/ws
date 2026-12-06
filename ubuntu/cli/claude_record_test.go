package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/claude"
)

// A hook that fails or finds a bad input must not break claude's session, and its stdout goes to
// the model: record prints on stderr alone and exits 0.
func TestClaudeRecordExitsZeroOnAFault(t *testing.T) {
	p, m := valuesProcess("---\n")
	m.Files[handles.ForkMark] = []byte("ci-3\n")
	status, stdout, stderr := runWs(p, "not json", "ubuntu", "guest", "claude", "record")
	if status != 0 || stdout != "" || !strings.Contains(stderr, "claude record:") {
		t.Errorf("status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
	good := `{"session_id":"0b1c2d3e-4f50-4a6b-8c7d-9e0f1a2b3c4d","cwd":"/root/p"}`
	status, stdout, stderr = runWs(p, good, "ubuntu", "guest", "claude", "record")
	if status != 0 || stdout != "" || stderr != "" || len(m.Files[claude.SessionsDir+"/2ba8a1832821dd7e.json"]) == 0 {
		t.Errorf("status = %d, stdout %q, stderr %q, files %v", status, stdout, stderr, m.Files)
	}
}
