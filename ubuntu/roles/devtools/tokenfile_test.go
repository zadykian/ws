package devtools_test

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/engine/core/step"
)

// tokenFile is the file of gh's token that mise wrote.
const tokenFile = "/etc/ws/gh-token" //nolint:gosec // G101: a file's path, no credential

// The run removes the file that ws wrote, and a second run plans nothing.
func TestDevtoolsRemovesTheTokenFileThatWsWrote(t *testing.T) {
	t.Parallel()
	m, e := machine(t)
	m.Files[tokenFile] = []byte(file.Header("#") + "\n# From a secret input.\ndummy-a\n")
	write(t, e, units(t, e, "file/devtools-gh-token"))
	if _, ok := m.Files[tokenFile]; ok {
		t.Errorf("%s stayed", tokenFile)
	}
	if got := changes(t, units(t, e, "file/devtools-gh-token")[0]); got != nil {
		t.Errorf("second plan = %q, want none", got)
	}
}

// A file there by hand stops the run, which keeps it and names its path, none of its text.
func TestDevtoolsKeepsATokenFileByHand(t *testing.T) {
	t.Parallel()
	m, e := machine(t)
	text := "dummy-a\n"
	m.Files[tokenFile] = []byte(text)
	_, err := step.Run(t.Context(), kind.Steps(units(t, e, "file/devtools-gh-token")), e.Out, false)
	if err == nil || !strings.Contains(err.Error(), tokenFile) || strings.Contains(err.Error(), "dummy-a") {
		t.Errorf("run = %v; want an error that names %s and none of its text", err, tokenFile)
	}
	if got := string(m.Files[tokenFile]); got != text {
		t.Errorf("%s = %q, want it kept", tokenFile, got)
	}
}
