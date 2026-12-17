package client

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// build bounds a build of the tree, which a cold cache makes slow.
const build = 5 * time.Minute

// serving bounds the release server, which serves until its case ends.
const serving = 10 * time.Minute

// release matches a release's tag, which install.sh takes as ws's version.
var release = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$`)

// runner shows the runner, which holds none of what setup installs or writes, so that each case
// reads setup's work.
func (m *mac) runner(t *testing.T) {
	ctx := t.Context()
	for _, args := range [][]string{{"sw_vers"}, {"uname", "-m"}, {"ssh", "-V"}} {
		e2e.Fatal(t, shown(ctx, args...).Exits(0))
	}
	shown(ctx, "ls", "-ld", "/", "/usr", "/usr/local", "/usr/local/bin")
	for _, path := range []string{
		"/Applications/Zed.app", m.home + "/Applications/Zed.app", m.home + "/.config/zed",
		"/Applications/Rex.app", m.home + "/Applications/Rex.app", "/Applications/Tailscale.app",
		m.home + "/Library/Fonts/" + font, "/Library/Fonts/" + font, m.home + "/.ssh/ws-auth",
		m.home + "/.ssh/ws-sign",
	} {
		if _, err := os.Stat(path); err == nil {
			e2e.Error(t, fmt.Errorf("the runner has %s already", path))
		}
	}
}

// usrLocal makes /usr/local and its bin root's, as on a Mac with Homebrew in /opt/homebrew.
func (m *mac) usrLocal(t *testing.T) {
	ctx := t.Context()
	for _, dir := range []string{"/usr/local", "/usr/local/bin"} {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			continue
		}
		if e2e.Run(ctx, "stat", "-f", "%u %Lp", dir).Text() == "0 755" {
			continue
		}
		t.Logf("%s was %s; made root's, 755", dir, e2e.Run(ctx, "stat", "-f", "%Su:%Sg %Lp", dir).Text())
		e2e.Fatal(t, e2e.Run(ctx, "sudo", "chown", "root:wheel", dir).Exits(0))
		e2e.Fatal(t, e2e.Run(ctx, "sudo", "chmod", "755", dir).Exits(0))
	}
}

// install runs install.sh on macOS through sudo, as a Mac runs it, from a release of this clone's
// build. install.sh refuses a ws that prints another version than its release, and Go stamps
// HEAD's tag as ws version. So where the build prints none, the case tags HEAD and builds again.
// It puts the job's build back at its end, so that the cases after it run as before.
func (m *mac) install(t *testing.T) {
	ctx := t.Context()
	tmp := t.TempDir()
	tagged := ""
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
		if tagged != "" {
			e2e.Run(ctx, "git", "update-ref", "-d", "refs/tags/"+tagged)
		}
	})

	r := e2e.Run(ctx, ws, "version")
	e2e.Fatal(t, r.Exits(0))
	tag := r.Text()
	if !release.MatchString(tag) {
		// update-ref makes the tag with no signature, whatever git's config asks of a tag. Its
		// empty old value fails where the clone has the tag.
		tag = "v0.2.0"
		e2e.Fatal(t, e2e.Run(ctx, "git", "update-ref", "refs/tags/"+tag, "HEAD", "").Exits(0))
		tagged = tag
	}

	serve := filepath.Join(tmp, "serve")
	dir := filepath.Join(serve, "download", tag)
	e2e.Fatal(t, os.MkdirAll(dir, 0o750))
	e2e.Fatal(t, built(ctx, filepath.Join(dir, "ws-darwin-arm64")))
	sum := e2e.Cmd{Args: []string{"shasum", "-a", "256", "ws-darwin-arm64"}, Dir: dir}.Run(ctx)
	e2e.Fatal(t, sum.Exits(0))
	e2e.Fatal(t, os.WriteFile(filepath.Join(dir, "ws.sha256"), []byte(sum.Stdout), 0o600))
	// A pre-release is never the latest, so WS_VERSION names it.
	var version []string
	if strings.Contains(tag, "-rc.") {
		version = []string{"WS_VERSION=" + tag}
	} else {
		e2e.Fatal(t, os.WriteFile(filepath.Join(serve, "latest"), []byte(tag+"\n"), 0o600))
	}
	server := filepath.Join(tmp, "serve-releases")
	e2e.Fatal(t, built(ctx, server, "./.tools/serve-releases"))
	port := filepath.Join(tmp, "port")
	background(t, serving, server, serve, "0", port)
	e2e.Fatal(t, e2e.Poll(ctx, 5*time.Second, 100*time.Millisecond, func(context.Context) error {
		if info, err := os.Stat(port); err != nil || info.Size() == 0 {
			return errors.New("serve-releases wrote no port")
		}
		return nil
	}))
	at, err := read(port)
	e2e.Fatal(t, err)

	e2e.Fatal(t, e2e.Run(ctx, "sudo", "rm", "-f", ws).Exits(0))
	args := append([]string{"sudo", "env", "WS_RELEASES_URL=http://127.0.0.1:" + strings.TrimRight(at, "\n")},
		version...)
	out := e2e.Cmd{Args: append(args, "sh", "install.sh"), Stdin: strings.NewReader("\n"), Show: os.Stdout}.Run(ctx)
	e2e.Fatal(t, out.Exits(0))
	lines := strings.Split(out.Text(), "\n")
	if err := e2e.Equal(lines[len(lines)-1], "install.sh: next, run: ws macos setup"); err != nil {
		e2e.Error(t, fmt.Errorf("install.sh's last line is not the next command: %w", err))
	}
	e2e.Error(t, stats(ctx, ws, "%Su:%Sg %Lp", "root:wheel 755"))
	e2e.Error(t, same(filepath.Join(dir, "ws-darwin-arm64"), ws))
	e2e.Error(t, shown(ctx, ws, "version").Exits(0))
	left, err := filepath.Glob("/usr/local/bin/.ws.*")
	e2e.Error(t, err)
	if len(left) > 0 {
		e2e.Error(t, fmt.Errorf("install.sh left a download in /usr/local/bin: %s", strings.Join(left, " ")))
	}

	if tagged != "" {
		e2e.Fatal(t, e2e.Run(ctx, "git", "update-ref", "-d", "refs/tags/"+tagged).Exits(0))
		tagged = ""
		install := e2e.Cmd{Args: []string{"sh", ".tools/install-build", "darwin", "arm64"}, Bound: build, Show: os.Stdout}
		e2e.Fatal(t, install.Run(ctx).Exits(0))
	}
}

// built builds the tree's ws, or its command package, for the Mac as file.
func built(ctx context.Context, file string, pkg ...string) error {
	args := append([]string{"sh", ".tools/build", "darwin", "arm64", file}, pkg...)
	return e2e.Cmd{Args: args, Bound: build, Show: os.Stdout}.Run(ctx).Exits(0)
}

// background runs the command until t ends, as the shell's & and its trap's kill did. t's context,
// done as t ends, stops it, and t's cleanup waits for it.
func background(t *testing.T, bound time.Duration, args ...string) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		e2e.Cmd{Args: args, Bound: bound, Show: os.Stdout}.Run(t.Context())
	}()
	t.Cleanup(func() { <-done })
}

// stats holds where stat -f format prints want for path.
func stats(ctx context.Context, path, format, want string) error {
	r := e2e.Run(ctx, "stat", "-f", format, path)
	if err := r.Exits(0); err != nil {
		return err
	}
	if err := e2e.Equal(r.Text(), want); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
