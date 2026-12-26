package secrets_test

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// runLine, addHint and enrollHint are the words of the task's refusals that a caller acts on.
const (
	runLine    = "ws ubuntu host setup --secrets"
	addHint    = "ws macos secrets add HOST"
	enrollHint = "ws macos servers enroll --server NAME"
)

// The host's paths under the fixture's prefix.
const (
	hostAgent  = "/run/ws/ssh-agent-host.sock"
	hostDeploy = "/var/lib/ws/keys/host/deploy.pub"
	hostSealed = "/var/lib/ws/secrets-key/secrets-key.cred"
	hostFleet  = "/var/lib/ws/secrets-key/fleet.cred"
	hostKeep   = "/run/ws/secretskey"
	hostLock   = "/run/ws/secrets.lock"
	hostRan    = "/var/lib/ws/secrets-key/ran"
	hostEmpty  = "/var/lib/ws/secrets-key/empty-inputs"
	hostWs     = "/usr/local/bin/ws"
)

// fakes stand in for the commands of the task that would reach the machine, GitHub or a key: each
// logs how the task called it under FAKE_LOG. fnox runs what follows its --, as fnox exec does.
// The task's exec of true exits FAKE_DECRYPT on the shared values, and FAKE_DECRYPT_PROFILE under
// a profile. mise prints FAKE_INPUTS as the state of the inputs.
var fakes = map[string]string{ //nolint:gosec // the fakes of commands, as systemd-creds, hold no secret
	"id":       `echo "${FAKE_UID:-0}"`,
	"hostname": `echo "${FAKE_HOST-ws-a}"`,
	"mise": `if [ "$*" = "-C $FAKE_SIDE -E ws,secrets settings get locked" ]; then
	echo "${FAKE_LOCKED-true}"
	exit 0
fi
if [ "$*" = "-C $FAKE_SIDE -E ws,secrets bootstrap secrets status --json" ]; then
	echo "$PWD" >>"$FAKE_LOG/mise-cwd"
	echo "${FAKE_INPUTS-[]}"
	exit "${FAKE_INPUTS_STATUS:-0}"
fi
echo "$*" >>"$FAKE_LOG/mise"
echo "$PWD" >>"$FAKE_LOG/mise-cwd"
echo "umask=$(umask) git=${GIT_SSH_COMMAND+s}${GIT_CONFIG_GLOBAL+g}${GIT_CONFIG_NOSYSTEM+n}${GIT_TERMINAL_PROMPT+p}" >>"$FAKE_LOG/mise-env"
exit "${FAKE_STATUS:-0}"`,
	"ssh": `echo "$*" >>"$FAKE_LOG/ssh"
echo 'git@github.com: Permission denied (publickey).' >&2
exit 255`,
	"fnox": `{
	echo "cwd=$PWD"
	echo "argv=$*"
	echo "key=${FNOX_AGE_KEY_FILE-}"
	echo "key_text=$(cat -- "$FNOX_AGE_KEY_FILE")"
	echo "age_key=${FNOX_AGE_KEY+set}"
	echo "age_identity=${FNOX_AGE_IDENTITY+set}"
	echo "config_dir=${FNOX_CONFIG_DIR-}"
	echo "config=$(ls -A -- "$FNOX_CONFIG_DIR")"
	echo "daemon=${FNOX_DAEMON-}"
} >>"$FAKE_LOG/fnox"
probe=FAKE_DECRYPT
[ "$1" != -P ] || probe=FAKE_DECRYPT_PROFILE
while [ "$1" != -- ]; do shift; done
shift
[ "$1" != true ] || exit "${!probe:-0}"
exec "$@"`,
	"systemd-creds": `echo "$*" >>"$FAKE_LOG/systemd-creds"
if [ "$2" = --name=ws-fleet-key ]; then
	[ -z "${FAKE_OPEN_FLEET:-}" ] || exit "$FAKE_OPEN_FLEET"
	echo IDENTITY-OF-THE-FAKE-FLEET-KEY
	exit 0
fi
[ -z "${FAKE_OPEN:-}" ] || exit "$FAKE_OPEN"
echo IDENTITY-OF-THE-FAKE-SECRETS-KEY`,
	"findmnt": `echo "$*" >>"$FAKE_LOG/findmnt"
echo "${FAKE_FSTYPE-tmpfs}"`,
}

// fakeWs stands in for /usr/local/bin/ws under the prefix. Its check of the files logs whether a key
// opened before it, prints FAKE_NAMES and exits FAKE_CHECK. Its list of the empty inputs prints
// FAKE_EMPTY and exits FAKE_EMPTY_STATUS. Any other call logs its arguments, and whether the
// bootstrap ran before it, and exits FAKE_WS.
const fakeWs = `if [ "$1 $2 $3 $4" = "ubuntu host secrets inputs" ]; then
	echo "$5 $6 key=$([ -e "$FAKE_LOG/systemd-creds" ] && echo open || echo none)" >>"$FAKE_LOG/check"
	printf '%b' "${FAKE_NAMES-WS_A\\nWS_A,WS_B\\n}"
	exit "${FAKE_CHECK:-0}"
fi
if [ "$*" = "ubuntu host secrets empty" ]; then
	printf '%b' "${FAKE_EMPTY-}"
	exit "${FAKE_EMPTY_STATUS:-0}"
fi
echo "$* bootstrap=$([ -e "$FAKE_LOG/mise" ] && echo ran || echo none)" >>"$FAKE_LOG/ws"
exit "${FAKE_WS:-0}"`

// fixture is a host for the task under a temporary directory. A prefix stands for /, a bare
// repository of secrets is on main, a work tree pushes to it, and the fakes come first in PATH.
// The host's agent socket, deploy key, secrets key and tmpfs are in place, as setup makes them, and
// the fleet key, as enroll seals it.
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
	root := t.TempDir()
	side, err := filepath.Abs("../../host")
	if err == nil {
		side, err = filepath.EvalSymlinks(side)
	}
	if err != nil {
		t.Fatal(err)
	}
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
	f.hostParts()
	for name, body := range fakes {
		effecttest.WriteProgram(t, filepath.Join(bin, name), "#!/bin/bash\n"+body+"\n")
	}
	f.git(root, "init", "-q", "--bare", "-b", "main", f.origin)
	f.git(root, "init", "-q", "-b", "main", f.seed)
	f.git(f.seed, "remote", "add", "origin", f.origin)
	f.push("fnox.toml", "root = true\n")
	f.push("fnox.ws-a.toml", "[providers.host]\ntype = \"age\"\n")
	f.env = map[string]string{
		"PATH": bin + ":/usr/bin:/bin", "HOME": filepath.Join(root, "home"), "TMPDIR": filepath.Join(root, "tmp"),
		"WS_SECRETS_REPO": f.origin, "WS_SECRETS_TEST_ROOT": f.prefix, "FAKE_LOG": f.logs, "FAKE_SIDE": side,
	}
	return f
}

// hostParts makes the host's parts that setup and the fleet key's command make before the task. They
// are its agent's socket, its deploy key, its two keys and the tmpfs, which findmnt's fake tells.
func (f *fixture) hostParts() {
	for _, d := range []string{"/run/ws", hostKeep, filepath.Dir(hostDeploy), filepath.Dir(hostSealed)} {
		if err := os.MkdirAll(f.prefix+d, 0o700); err != nil {
			f.t.Fatal(err)
		}
	}
	for p, text := range map[string]string{hostDeploy: "ecdsa-sha2-nistp256 AAAA deploy\n", hostSealed: "sealed\n", hostFleet: "fleet\n"} {
		if err := os.WriteFile(f.prefix+p, []byte(text), 0o600); err != nil {
			f.t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(f.prefix+hostWs), 0o700); err != nil {
		f.t.Fatal(err)
	}
	effecttest.WriteProgram(f.t, f.prefix+hostWs, "#!/bin/bash\n"+fakeWs+"\n")
	// A socket's path has a cap of 108 bytes, so the socket starts short and moves in.
	short, err := os.MkdirTemp("", "s")
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = os.RemoveAll(short) })
	l, err := (&net.ListenConfig{}).Listen(f.t.Context(), "unix", filepath.Join(short, "a"))
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = l.Close() })
	if err := os.Rename(filepath.Join(short, "a"), f.prefix+hostAgent); err != nil {
		f.t.Fatal(err)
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

// push commits a file to origin's main.
func (f *fixture) push(name, text string) {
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
