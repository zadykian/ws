package lazygit_test

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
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

// macBase64 stands in for macOS's base64, which takes no option such as GNU's -w and wraps no line.
const macBase64 = "[ $# -eq 0 ] || { echo \"base64: invalid option -- $1\" >&2; exit 64; }\nexec /usr/bin/base64 -w0\n"

// A copy goes to the terminal as OSC 52, whatever the text holds, and writes nothing else. It runs
// with GNU's base64, which wraps a long text, and with macOS's.
func TestACopyIsOSC52ToTheTerminal(t *testing.T) {
	t.Parallel()
	text := "a \"b\" $c `d` \\e\nf " + strings.Repeat("long ", 30)
	mac := t.TempDir()
	effecttest.WriteProgram(t, filepath.Join(mac, "base64"), "#!/bin/sh\n"+macBase64)
	for name, path := range map[string]string{"GNU's": "/usr/bin:/bin", "macOS's": mac + ":/usr/bin:/bin"} {
		tty := filepath.Join(t.TempDir(), "tty")
		script := strings.ReplaceAll(command(t, "os.copyToClipboardCmd", "{{text}}", text), "/dev/tty", tty)
		cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", script) //nolint:gosec // the config's own command
		cmd.Env = []string{"PATH=" + path}
		if out, err := cmd.CombinedOutput(); err != nil || len(out) != 0 {
			t.Fatalf("with %s base64: %v: %q", name, err, out)
		}
		written, err := os.ReadFile(tty) //nolint:gosec // the test's own file
		if err != nil {
			t.Fatal(err)
		}
		if want := "\033]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\a"; string(written) != want {
			t.Errorf("with %s base64, terminal got %q, want %q", name, written, want)
		}
	}
}

// A guest's link goes where a copy does.
func TestALinkIsCopied(t *testing.T) {
	t.Parallel()
	link := command(t, "os.openLink", "{{link}}", "x")
	if copied := command(t, "os.copyToClipboardCmd", "{{text}}", "x"); link != copied {
		t.Errorf("openLink runs %q, a copy %q", link, copied)
	}
}
