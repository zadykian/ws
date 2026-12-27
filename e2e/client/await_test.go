package client

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// sshAwait checks that a second first session waits for the login of the first, by the Mac's own
// ssh, zsh and ps. No server answers the runner, so a ProxyCommand that says nothing holds each
// login. The marker sits beside ControlPath's socket, which proves that ssh gives its Match the same %C.
func (m *mac) sshAwait(t *testing.T) {
	ctx := t.Context()
	socket, err := sshSetting(ctx, "host.srv", "controlpath")
	e2e.Fatal(t, err)
	if !strings.HasPrefix(socket, m.home+"/.ssh/ws/") {
		e2e.Fatal(t, fmt.Errorf("ssh -G host.srv gives the ControlPath %q, want one in ~/.ssh/ws", socket))
	}
	marker := socket + ".login"
	if _, err := os.Stat(marker); err == nil {
		e2e.Error(t, fmt.Errorf("ssh -G left %s, which would hold the next session", marker))
	}

	names := func(ssh login) func(context.Context) error {
		return func(context.Context) error {
			text, err := read(marker)
			if err != nil {
				return err
			}
			pid, _, _ := strings.Cut(text, " ")
			return e2e.Equal(pid, strconv.Itoa(ssh.Process.Pid))
		}
	}
	first := stalled(t)
	if err := e2e.Poll(ctx, 20*time.Second, 100*time.Millisecond, names(first)); err != nil {
		e2e.Fatal(t, fmt.Errorf("the marker of the first ssh: %w%s", err, evidence(ctx, marker, first)))
	}
	start := time.Now()
	e2e.Error(t, e2e.Run(ctx, "ssh", "-O", "check", "host.srv").Refused())
	_, err = sshSetting(ctx, "host.srv", "controlpath")
	e2e.Error(t, err)
	if took := time.Since(start); took > 20*time.Second {
		e2e.Error(t, fmt.Errorf("ssh -O check and ssh -G took %s beside a login, want no wait", took))
	}

	second := stalled(t)
	time.Sleep(3 * time.Second)
	if err := names(first)(ctx); err != nil {
		e2e.Error(t, fmt.Errorf("the marker while the second ssh waits for the first: %w%s", err, evidence(ctx, marker, first, second)))
	}
	end(first.Cmd)
	if err := e2e.Poll(ctx, 20*time.Second, 100*time.Millisecond, names(second)); err != nil {
		e2e.Error(t, fmt.Errorf("the marker of the second ssh, once the first ended: %w%s", err, evidence(ctx, marker, first, second)))
	}
	end(second.Cmd)
}

// login is an ssh that logs in, and the file that takes its stderr.
type login struct {
	*exec.Cmd
	stderr string
}

// stalled starts an ssh to host.srv whose login gets no answer. It ends with the test at the latest.
func stalled(t *testing.T) login {
	t.Helper()
	stderr, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	e2e.Fatal(t, err)
	defer func() { _ = stderr.Close() }()
	// ssh puts an exec of its own before the command. A second one fails in bash, and so does the login.
	cmd := exec.CommandContext(t.Context(), "ssh", "-o", "ProxyCommand=sleep 120", "host.srv", "true")
	// ssh runs the Match by $SHELL, zsh in the Mac's terminals and bash on the runner.
	cmd.Env = append(os.Environ(), "SHELL=/bin/zsh")
	cmd.Stderr = stderr
	// The ssh leads a process group of its own, so that its end takes the ProxyCommand along.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	e2e.Fatal(t, cmd.Start())
	t.Cleanup(func() { end(cmd) })
	return login{cmd, stderr.Name()}
}

// evidence tells what ws's command goes by, for a failure: the marker, and the logins by the ps that
// the command runs. An ssh that ended by itself says why on its stderr.
func evidence(ctx context.Context, marker string, logins ...login) string {
	text, err := read(marker)
	b := fmt.Sprintf("\nat %d the marker holds %q, error %v", time.Now().UnixMilli(), text, err)
	for _, l := range logins {
		pid := strconv.Itoa(l.Process.Pid)
		ps := e2e.Run(ctx, "ps", "-ww", "-o", "pid=", "-o", "ppid=", "-o", "etime=", "-o", "args=", "-p", pid)
		said, err := read(l.stderr)
		b += fmt.Sprintf("\nssh %s: ps exits %d and shows %q; its stderr is %q, error %v", pid, ps.Code, ps.Text(), said, err)
	}
	return b
}

// end kills the ssh with its ProxyCommand, and takes its status, which says nothing here.
func end(cmd *exec.Cmd) {
	if cmd.ProcessState == nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
	}
}
