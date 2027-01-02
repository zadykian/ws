// Package client holds the e2e cases of two jobs, TestCases of client and TestStick of stick. Each
// runs as the runner's user on a Mac runner of its own, from the checkout's root.
package client

import (
	"context"
	"fmt"
	"io"
	"os"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// ws is the Mac's ws, which the job's build and install.sh write.
const ws = "/usr/local/bin/ws"

// font is the file of the regular style of the font that Zed's settings name.
const font = "JetBrainsMonoNerdFontMono-Regular.ttf"

// mac is the runner as the cases share it, each taking it as the one before left it.
type mac struct {
	// home is the user's home, where the shell's ~ led.
	home string
	// trace holds the sudo that counts its calls, first on the PATH of setup and mise.
	trace string
}

// TestCases runs the client job's cases in order, a scripted case a file of the shell's. A check
// inside a case takes no name, as the shell printed none. The cases share one machine, and t.Setenv
// keeps it from running in parallel.
func TestCases(t *testing.T) {
	e2e.Gate(t)
	home := homeAtRoot(t)
	key, err := softwareKey(t.Context())
	e2e.Fatal(t, err)
	// Each run of ws takes the runner's key from here, as setup and the doctor must read one list.
	t.Setenv("WS_KEYS", "[{name: runner, key: "+key+", card: true}]")
	m := &mac{home: home, trace: traceSudo(t)}
	for _, c := range []struct {
		name  string
		cases func(t *testing.T)
	}{
		{"10-runner", m.runner},
		{"15-usr-local", m.usrLocal},
		{"16-install", m.install},
		{"20-conf", m.conf},
		{"22-server", m.server},
		{"23-cidata", m.cidata},
		{"25-image", m.image},
		{"28-bootstrap", m.bootstrap},
		{"29-rex", m.rex},
		{"30-terminal", m.terminal},
		{"44-tailscale", m.tailscale},
		{"45-again", m.again},
		{"46-github", m.github},
		{"47-zed", m.zed},
		{"48-zed-keymap", m.zedKeymap},
		{"49-status", m.status},
		{"50-sshconfig", m.sshConfig},
		{"55-sshg", m.sshG},
		{"56-keys", m.keys},
		{"57-sshawait", m.sshAwait},
		{"58-secrets", m.secrets},
		{"60-doctor", m.doctor},
		{"62-sudo", m.sudo},
		{"63-updates", m.updates},
		{"64-fresh", m.fresh},
		{"65-lazygit", m.lazygit},
		{"81-keyboard", m.keyboard},
		{"82-desktop", m.desktop},
		{"83-devtools", m.devtools},
		{"84-docker", m.docker},
		{"85-ws", m.wsBuild},
		{"86-dotnet", m.dotnet},
		{"87-zsh", m.zsh},
		{"88-power", m.power},
		{"89-values-check", m.valuesCheck},
		{"91-claude", m.claude},
		{"92-second", m.second},
		{"93-claude-toolkit", m.claudeToolkit},
		{"94-remove", m.remove},
		{"96-converged", m.converged},
	} {
		e2e.Script(t, c.name, c.cases)
	}
}

// homeAtRoot gives the user's home. It stops the test outside the checkout's root, where the cases
// read, build and archive the tree.
func homeAtRoot(t *testing.T) string {
	t.Helper()
	if _, err := os.Stat("install.sh"); err != nil {
		e2e.Fatal(t, fmt.Errorf("the cases run from the checkout's root: %w", err))
	}
	home, err := os.UserHomeDir()
	e2e.Fatal(t, err)
	return home
}

// shown runs the command with its output shown as it runs, as the shell printed it.
func shown(ctx context.Context, args ...string) e2e.Result {
	return e2e.Cmd{Args: args, Show: os.Stdout}.Run(ctx)
}

// joined runs the command with its stderr joined to its stdout, as the shell's 2>&1 into a variable.
func joined(ctx context.Context, args ...string) e2e.Result {
	return e2e.Cmd{Args: args, Show: io.Discard}.Run(ctx)
}

// same holds where the files hold the same bytes, as cmp -s does.
func same(got, want string) error {
	a, err := read(got)
	if err != nil {
		return err
	}
	b, err := read(want)
	if err != nil {
		return err
	}
	if a != b {
		return fmt.Errorf("%s is not %s", got, want)
	}
	return nil
}

// read gives the file's text.
func read(path string) (string, error) {
	b, err := os.ReadFile(path) //nolint:gosec // a case reads the paths it names
	return string(b), err
}

// isFile holds where the path names a regular file, as test -f does.
func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// exists holds where the path names a file, as test -e does.
func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
