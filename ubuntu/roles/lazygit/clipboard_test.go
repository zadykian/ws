package lazygit_test

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// command returns the config's command at key, with placeholder filled as lazygit quotes text.
func command(t *testing.T, key, placeholder, text string) string {
	t.Helper()
	v, _ := leaves(t)[key].(string)
	if v == "" {
		t.Fatalf("no %s", key)
	}
	quoted := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "`", "\\`").Replace(text)
	return strings.ReplaceAll(v, placeholder, `"`+quoted+`"`)
}

// A copy goes to the terminal as OSC 52, whatever the text holds, and writes nothing else. A file
// stands for the terminal.
func TestACopyIsOSC52ToTheTerminal(t *testing.T) {
	tty := filepath.Join(t.TempDir(), "tty")
	text := "a \"b\" $c `d` \\e\nf"
	script := strings.ReplaceAll(command(t, "os.copyToClipboardCmd", "{{text}}", text), "/dev/tty", tty)
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", script) //nolint:gosec // the config's own command
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	if out, err := cmd.CombinedOutput(); err != nil || len(out) != 0 {
		t.Fatalf("%v: %q", err, out)
	}
	written, err := os.ReadFile(tty) //nolint:gosec // the test's own file
	if err != nil {
		t.Fatal(err)
	}
	if want := "\033]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\a"; string(written) != want {
		t.Errorf("terminal got %q, want %q", written, want)
	}
}

// A link goes where a copy does.
func TestALinkIsCopied(t *testing.T) {
	link := command(t, "os.openLink", "{{link}}", "x")
	if copied := command(t, "os.copyToClipboardCmd", "{{text}}", "x"); link != copied {
		t.Errorf("openLink runs %q, a copy %q", link, copied)
	}
}
