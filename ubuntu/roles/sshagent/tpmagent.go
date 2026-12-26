package sshagent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// TPMAgent is ssh-tpm-agent as Ubuntu's package installs it.
const TPMAgent = "/usr/bin/ssh-tpm-agent"

const (
	// readyTime bounds ssh-tpm-agent's start, until it lists its key, and listPause parts two lists.
	readyTime = 10 * time.Second
	listPause = 5 * time.Millisecond
	// stopTime is how long ssh-tpm-agent may take to end after its SIGTERM.
	stopTime = 5 * time.Second
)

// ServeTPM answers each connection of l by the key of dir that the TPM holds, until ctx ends, and
// then closes l. ssh-tpm-agent signs, behind ws. It accepts before it takes in its keys, and so
// refuses the request that started it: ws accepts from l once ssh-tpm-agent lists the key.
func ServeTPM(ctx context.Context, l net.Listener, dir string, out io.Writer, log func(string)) error {
	return serveBehind(ctx, l, []string{TPMAgent, "--key-dir", dir}, out, log)
}

// serveBehind is ServeTPM by the command argv, whose output goes to out. Its end is serveBehind's.
func serveBehind(ctx context.Context, l net.Listener, argv []string, out io.Writer, log func(string)) error {
	run, end := context.WithCancelCause(ctx)
	defer end(nil)
	conn, cmd, err := startBehind(run, argv, out)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		_ = cmd.Wait()
		end(fmt.Errorf("%s ended: %s", argv[0], cmd.ProcessState))
	}()
	a, keyErr := firstKey(conn)
	if keyErr == nil {
		end(Serve(run, l, a, log))
	}
	end(nil)
	<-ended
	if ctx.Err() != nil {
		return nil
	}
	if keyErr != nil {
		// The list fails before or after the wait sees the end, so the error names both.
		return fmt.Errorf("%q gives no key: %w; it ended: %s", argv, keyErr, cmd.ProcessState)
	}
	return context.Cause(run)
}

// startBehind starts argv on a socket of its own, passed as systemd passes one, and connects to it.
// The socket's name is gone before startBehind returns, so no other process reaches the agent.
func startBehind(ctx context.Context, argv []string, out io.Writer) (net.Conn, *exec.Cmd, error) {
	dir, err := os.MkdirTemp("", "ws-ssh-agent-")
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	l, err := net.ListenUnix("unix", &net.UnixAddr{Net: "unix", Name: filepath.Join(dir, "agent.sock")})
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = l.Close() }()
	passed, err := l.File()
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = passed.Close() }()
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", l.Addr().String())
	if err != nil {
		return nil, nil, err
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // ssh-tpm-agent, or a test's stand-in
	// ssh-tpm-agent takes the socket by LISTEN_FDS alone, and needs none of ws's own variables.
	cmd.Env = []string{"LISTEN_FDS=1"}
	cmd.ExtraFiles = []*os.File{passed}
	cmd.Stdout, cmd.Stderr = out, out
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = stopTime
	if err := cmd.Start(); err != nil {
		return nil, nil, errors.Join(err, conn.Close())
	}
	return conn, cmd, nil
}

// firstKey waits for the agent at conn to list a key, and returns the agent of that key alone.
func firstKey(conn net.Conn) (One, error) {
	if err := conn.SetDeadline(time.Now().Add(readyTime)); err != nil {
		return One{}, err
	}
	client := agent.NewClient(conn)
	for {
		keys, err := client.List()
		if err != nil {
			return One{}, err
		}
		if len(keys) > 0 {
			signers, err := client.Signers()
			if err != nil {
				return One{}, err
			}
			return One{signer: &inTurn{Signer: signers[0]}, comment: keys[0].Comment}, conn.SetDeadline(time.Time{})
		}
		time.Sleep(listPause)
	}
}

// inTurn signs one request at a time, as ssh-tpm-agent does. x/crypto's client would copy each that
// waits, which takes the guest's agent past its memory's cap.
type inTurn struct {
	ssh.Signer
	mu sync.Mutex
}

// Sign waits for its turn.
func (s *inTurn) Sign(rand io.Reader, data []byte) (*ssh.Signature, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Signer.Sign(rand, data)
}
