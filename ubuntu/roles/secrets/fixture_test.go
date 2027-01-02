package secrets_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// runLine and enrollHint are the words of the task's refusals that a caller acts on.
const (
	runLine    = "ws ubuntu host setup --secrets"
	enrollHint = "ws macos servers enroll NAME"
)

// The host's paths under the fixture's prefix.
const (
	hostSeal   = "/var/lib/ws/keys/host/deploy.cred"
	hostDeploy = "/var/lib/ws/keys/host/deploy.pub"
	hostFleet  = "/var/lib/ws/secrets-key/fleet.cred"
	hostKeep   = "/run/ws/secretskey"
	hostLock   = "/run/ws/secrets.lock"
	hostRan    = "/var/lib/ws/secrets-key/ran"
	hostEmpty  = "/var/lib/ws/secrets-key/empty-inputs"
	hostWs     = "/usr/local/bin/ws"
)

// fixture is a host for a copy of the task under a temporary directory. A prefix stands for /, a bare
// repository of secrets is on main, a work tree pushes to it, and the fakes come first in PATH.
// The host's deploy key and tmpfs are in place, as setup makes them, and the fleet key, as enroll
// seals it.
type fixture struct {
	t      *testing.T
	root   string
	prefix string
	origin string
	seed   string
	logs   string
	side   string
	task   string
	env    map[string]string
}

func newFixture(t *testing.T) *fixture {
	if runtime.GOOS != "linux" {
		t.Skip("the task runs on a Linux server alone")
	}
	// The task prints the real path of its directory.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	side := filepath.Join(root, "host")
	f := &fixture{
		t: t, root: root, prefix: filepath.Join(root, "prefix"), origin: filepath.Join(root, "origin.git"),
		seed: filepath.Join(root, "seed"), logs: filepath.Join(root, "logs"), side: side,
		task: filepath.Join(side, "mise-tasks/secrets"),
	}
	bin := filepath.Join(root, "bin")
	for _, d := range []string{bin, f.logs, filepath.Join(root, "home"), filepath.Join(root, "tmp")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	f.copyTask()
	f.hostParts()
	for name, body := range fakes {
		effecttest.WriteProgram(t, filepath.Join(bin, name), "#!/bin/bash\n"+body+"\n")
	}
	f.git(root, "init", "-q", "--bare", "-b", "main", f.origin)
	f.git(root, "init", "-q", "-b", "main", f.seed)
	f.git(f.seed, "remote", "add", "origin", f.origin)
	f.push("root = true\n")
	f.env = map[string]string{
		"PATH": bin + ":/usr/bin:/bin", "HOME": filepath.Join(root, "home"), "TMPDIR": filepath.Join(root, "tmp"),
		"WS_SECRETS_REPO": f.origin, "FAKE_LOG": f.logs, "FAKE_SIDE": side,
		"FAKE_KEEP": f.prefix + hostKeep,
	}
	return f
}

// copyTask copies the task beside a link to the roles, with the prefix before each of the host's
// paths.
func (f *fixture) copyTask() {
	roles, err := filepath.Abs("..")
	if err != nil {
		f.t.Fatal(err)
	}
	text, err := os.ReadFile("../../host/mise-tasks/secrets")
	if err != nil {
		f.t.Fatal(err)
	}
	task := string(text)
	// The quotes keep a prefix with a space one word of Bash.
	quoted := "'" + f.prefix + "'"
	forms := []string{"=/var/lib/ws/", "=/run/ws/", "=/usr/local/bin/ws"}
	for _, form := range forms {
		if !strings.Contains(task, form) {
			f.t.Fatalf("the task holds no %s", form)
		}
		task = strings.ReplaceAll(task, form, "="+quoted+form[1:])
	}
	// The task deletes and moves files, and an agent runs this test as root: no path may stay bare.
	for line := range strings.Lines(task) {
		for _, form := range forms {
			p := strings.TrimSuffix(form[1:], "/")
			if !strings.HasPrefix(strings.TrimSpace(line), "#") &&
				strings.Contains(strings.ReplaceAll(line, quoted+p, ""), p) {
				f.t.Fatalf("the task holds %s in another form than %s: %s", p, form, line)
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(f.task), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(f.task, []byte(task), 0o600); err != nil { //nolint:gosec // the copy under the test's own directory
		f.t.Fatal(err)
	}
	if err := os.Symlink(roles, filepath.Join(f.root, "roles")); err != nil {
		f.t.Fatal(err)
	}
}

// hostParts makes the host's parts that setup and the fleet key's command make before the task. They
// are its deploy key, sealed, and its .pub, the fleet key and the tmpfs, which findmnt's fake tells.
func (f *fixture) hostParts() {
	for _, d := range []string{"/run/ws", hostKeep, filepath.Dir(hostDeploy), filepath.Dir(hostFleet)} {
		if err := os.MkdirAll(f.prefix+d, 0o700); err != nil {
			f.t.Fatal(err)
		}
	}
	for p, text := range map[string]string{
		hostSeal: "sealed\n", hostDeploy: "ecdsa-sha2-nistp256 AAAA deploy\n", hostFleet: "fleet\n",
	} {
		if err := os.WriteFile(f.prefix+p, []byte(text), 0o600); err != nil {
			f.t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(f.prefix+hostWs), 0o700); err != nil {
		f.t.Fatal(err)
	}
	effecttest.WriteProgram(f.t, f.prefix+hostWs, "#!/bin/bash\n"+fakeWs+"\n")
}

// keepsNoKey fails the test where the tmpfs still holds a file, as a key that stands open.
func (f *fixture) keepsNoKey() {
	f.t.Helper()
	if left, err := os.ReadDir(f.prefix + hostKeep); err != nil || len(left) != 0 {
		f.t.Errorf("the tmpfs holds %d files after the task, %v; want each key gone", len(left), err)
	}
}

// git runs git in dir with an environment of its own, so that no config of the caller's applies.
func (f *fixture) git(dir string, args ...string) string {
	args = append([]string{"-c", "user.name=ws", "-c", "user.email=ws@example.invalid", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.CommandContext(f.t.Context(), "git", args...) //nolint:gosec // the test's own git arguments
	cmd.Dir = dir
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + f.root, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// push commits fnox.toml to origin's main.
func (f *fixture) push(text string) {
	const name = "fnox.toml"
	if err := os.WriteFile(filepath.Join(f.seed, name), []byte(text), 0o600); err != nil {
		f.t.Fatal(err)
	}
	f.git(f.seed, "add", name)
	f.git(f.seed, "commit", "-q", "-m", name)
	f.git(f.seed, "push", "-q", "origin", "main")
}

// run runs the task with args and the fixture's environment alone, and returns its exit code and
// its output.
func (f *fixture) run(args ...string) (int, string) {
	cmd := f.command(args...)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		f.t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), string(out)
}

// command is the task with args and the fixture's environment alone.
func (f *fixture) command(args ...string) *exec.Cmd {
	cmd := exec.CommandContext(f.t.Context(), "bash", append([]string{f.task}, args...)...) //nolint:gosec // the task under test
	cmd.Dir = f.root
	for k, v := range f.env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	return cmd
}

// log returns what a fake logged, empty where it never ran.
func (f *fixture) log(name string) string {
	text, err := os.ReadFile(filepath.Join(f.logs, name)) //nolint:gosec // the test's own log
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		f.t.Fatal(err)
	}
	return string(text)
}

func (f *fixture) clone() string {
	return filepath.Join(f.prefix, "var/lib/ws/secrets")
}

// cloned fails the test unless the clone is root's alone and at origin's main.
func (f *fixture) cloned() {
	info, err := os.Stat(f.clone())
	if err != nil {
		f.t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		f.t.Errorf("the clone's mode is %v, want 0700", info.Mode().Perm())
	}
	if got, want := f.git(f.clone(), "rev-parse", "HEAD"), f.git(f.origin, "rev-parse", "main"); got != want {
		f.t.Errorf("the clone is at %s, want origin's main, %s", got, want)
	}
}

// refused fails the test unless the task exited 1 with want in its output, and ran no bootstrap.
func (f *fixture) refused(code int, out, want string) {
	if code != 1 || !strings.Contains(out, want) {
		f.t.Errorf("the task exits %d, want 1 and %q:\n%s", code, want, out)
	}
	if got := f.log("mise"); got != "" {
		f.t.Errorf("mise ran %q, want no run", got)
	}
}
