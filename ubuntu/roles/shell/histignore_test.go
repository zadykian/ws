package shell_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// historyBlock returns the paragraph of files/bashrc that sets HISTIGNORE and the hook that goes
// with it.
func historyBlock(t *testing.T) string {
	text, err := os.ReadFile("files/bashrc")
	if err != nil {
		t.Fatal(err)
	}
	for _, para := range strings.Split(string(text), "\n\n") {
		if strings.Contains(para, "\nHISTIGNORE=") {
			return para + "\n"
		}
	}
	t.Fatal("files/bashrc sets no HISTIGNORE")
	return ""
}

// An interactive bash with that paragraph keeps no line that holds a token's shape in its history
// file, and keeps the others. It sees a heredoc's body and a quoted string's later lines too. The
// bash reads no rc file, as the rest of bashrc loads the machine's ble.sh.
func TestHistoryKeepsNoLineWithATokensShape(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	dir := t.TempDir()
	tokens := []string{
		"ghp_" + strings.Repeat("a", 36), "gho_" + strings.Repeat("b", 36), "ghs_" + strings.Repeat("c", 36),
		"ghu_" + strings.Repeat("i", 36), "ghr_" + strings.Repeat("j", 76), "github_pat_" + strings.Repeat("d", 30), "sk-ant-api03-" + strings.Repeat("e", 30),
		"AGE-SECRET-KEY-1" + strings.Repeat("F", 58), "'-----BEGIN OPENSSH PRIVATE KEY-----'",
	}
	input := historyBlock(t)
	for _, tok := range tokens {
		input += "echo " + tok + " >/dev/null\n"
	}
	later := "ghp_" + strings.Repeat("g", 36)
	tokens = append(tokens, later)
	input += "cat <<EOF >/dev/null\n" + later + "\nEOF\n"
	input += "echo 'one\n" + later + "h' >/dev/null\n"
	input += "echo kept >/dev/null\nexit\n"
	cmd := exec.CommandContext(t.Context(), bash, "--norc", "--noprofile", "-i") //nolint:gosec // G204: the PATH's bash, with fixed arguments
	cmd.Env = []string{"HOME=" + dir, "HISTFILE=" + filepath.Join(dir, "history"), "PATH=/usr/bin:/bin", "TERM=dumb"}
	cmd.Stdin = strings.NewReader(input)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("bash: %v\n%s", err, out)
	}
	history, err := os.ReadFile(filepath.Join(dir, "history")) //nolint:gosec // the test's own file
	if err != nil {
		t.Fatal(err)
	}
	for _, tok := range tokens {
		if strings.Contains(string(history), tok) {
			t.Errorf("the history keeps the line with %.10s…", tok)
		}
	}
	if !strings.Contains(string(history), "echo kept") {
		t.Errorf("the history lost the line with no token:\n%s", history)
	}
}
