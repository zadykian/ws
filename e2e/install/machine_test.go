// Package install holds the install job's cases: install.sh's, ws update's and the answers'. Each
// top-level test runs from the tree's root, by a step of its own. The tests run as the runner's
// user, and run sudo where a command needs root. The cases of install.sh and ws update replace
// /usr/local/bin/ws. So they run on GitHub's runner, or on a spare machine where WS_SPARE_MACHINE
// is 1, and never on a server.
package install

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// bin is where install.sh and ws update write ws.
	bin = "/usr/local/bin"
	// ws is the machine's ws, which the cases replace.
	ws = "/usr/local/bin/ws"
	// downloads matches what a run of install.sh or ws update leaves beside ws while it writes.
	downloads = "/usr/local/bin/.ws.*"
)

// buildBound bounds a build of the tree's Go, which a runner's cold cache makes slow. It stays under
// the shortest -test.timeout of a test that builds, TestInstall's 3m, so the bound ends a hung build.
const buildBound = 2 * time.Minute

// cleanupBound bounds the commands that put the machine back as a test ends.
const cleanupBound = time.Minute

// asRoot gives the command args run as root, through sudo where the test runs as a user.
func asRoot(args ...string) []string {
	if os.Geteuid() == 0 {
		return args
	}
	return append([]string{"sudo"}, args...)
}

// run runs the command and wants it to exit 0.
func run(ctx context.Context, args ...string) error {
	return e2e.Run(ctx, args...).Exits(0)
}

// refuse refuses a place where the cases may not replace ws. That is root's account on a machine
// that is not spare, or a machine that is neither GitHub's runner nor spare. getenv reads the
// environment.
func refuse(getenv func(string) string) error {
	if os.Geteuid() == 0 && getenv("WS_SPARE_MACHINE") == "" {
		return errors.New("run it as a user with sudo")
	}
	if getenv("GITHUB_ACTIONS")+getenv("WS_SPARE_MACHINE") == "" {
		return errors.New("it replaces /usr/local/bin/ws: run it on a runner or a spare machine")
	}
	return nil
}

// nothingLeft fails where a run left a download in /usr/local/bin.
func nothingLeft() error {
	left, err := filepath.Glob(downloads)
	if err != nil {
		return err
	}
	if len(left) > 0 {
		return fmt.Errorf("a run left a download: %v", left)
	}
	return nil
}

// serve builds serve-releases into tmp and serves tmp/serve on a free port of loopback, as GitHub
// serves the releases, until t ends. It returns the server's address.
func serve(t *testing.T, tmp string) string {
	t.Helper()
	ctx := t.Context()
	gotool := e2e.Run(ctx, "./.tools/run", "-path", "go")
	if err := gotool.Exits(0); err != nil {
		t.Fatal(err)
	}
	server := filepath.Join(tmp, "serve-releases")
	build := e2e.Cmd{Args: []string{gotool.Text(), "build", "-o", server, "./.tools/serve-releases"}, Bound: buildBound}
	if err := build.Run(ctx).Exits(0); err != nil {
		t.Fatal(err)
	}
	port := filepath.Join(tmp, "port")
	cmd := exec.Command(server, filepath.Join(tmp, "serve"), "0", port) //nolint:gosec // the server this test built
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	var text []byte
	err := e2e.Poll(ctx, 5*time.Second, 100*time.Millisecond, func(context.Context) error {
		var err error
		// The port's line ends with a newline: a line that lacks one is half written.
		if text, err = os.ReadFile(port); err == nil && !strings.HasSuffix(string(text), "\n") { //nolint:gosec // the server's own file
			err = errors.New("serve-releases wrote no port yet")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return "http://127.0.0.1:" + strings.TrimSpace(string(text))
}
