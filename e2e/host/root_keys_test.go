package host

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// rootKeysFile is root's keys, which hold WS_KEYS alone after a run.
const rootKeysFile = "/root/.ssh/authorized_keys"

// firstBootMark is cloud-init's mark of a step that it takes once, after it wrote its files.
const firstBootMark = "/var/lib/cloud/instance/sem/config_scripts_user"

// rootKeys checks that main holds the host's keys from its first boot, and that a key which WS_KEYS
// lacks loses its login. The host takes a stray one here.
func rootKeys(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	e2e.Check(t, "main's root holds the keys of the host's WS_KEYS alone", same(rootKeysFile, inMain("cat", rootKeysFile)...))
	// cloud-init marks scripts_user once, as main's first boot ends. main's setup writes root's file
	// after that mark, and only where the first boot gave other keys.
	e2e.Check(t, "main's root took its keys at its first boot", ran(inMain("test", rootKeysFile, "-ot", firstBootMark)...))
	held, err := os.ReadFile(rootKeysFile)
	e2e.Fatal(t, err)
	stray := filepath.Join(t.TempDir(), "stray")
	e2e.Fatal(t, e2e.Run(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "stray", "-f", stray).Exits(0))
	listed, err := text(ctx, "ssh-keygen", "-l", "-f", stray+".pub")
	e2e.Fatal(t, err)
	sum := strings.Fields(listed)[1]
	line, err := os.ReadFile(stray + ".pub") //nolint:gosec // the key made above
	e2e.Fatal(t, err)
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
		if err := putRootKeys(ctx, string(held)); err != nil {
			t.Error(err)
		}
	})
	e2e.Fatal(t, putRootKeys(ctx, string(held)+string(line)))
	e2e.Check(t, "a plan names the fingerprint of a key that WS_KEYS lacks", rootKeysUnit("read", "remove "+sum))
	e2e.Must(t, "a run removes the key, and names it at its end", rootKeysUnit("write", sum+" left "+rootKeysFile))
	e2e.Check(t, "root's file holds what it held before the key", func(context.Context) error {
		got, err := os.ReadFile(rootKeysFile)
		if err != nil {
			return err
		}
		return e2e.Equal(string(got), string(held))
	})
	e2e.Check(t, "the removal leaves nothing to do", plan(0))
}

// putRootKeys writes root's keys, at the mode that ws gives them.
func putRootKeys(ctx context.Context, text string) error {
	return e2e.Cmd{Args: []string{"install", "-m", "600", "/dev/stdin", rootKeysFile}, Stdin: strings.NewReader(text)}.Run(ctx).Exits(0)
}

// rootKeysUnit is a case whose verb on root's keys exits 0 with no warning, and prints want.
func rootKeysUnit(verb, want string) func(context.Context) error {
	return func(ctx context.Context) error {
		r := e2e.Cmd{Args: []string{ws, "unit", verb, "keys/security-root"}, Dir: "/opt/ws/ubuntu/host"}.Run(ctx)
		if err := r.Clean(0); err != nil {
			return err
		}
		if out := r.Stdout + r.Stderr; !strings.Contains(out, want) {
			return fmt.Errorf("ws unit %s printed no %q:\n%s", verb, want, out)
		}
		return nil
	}
}
