package host

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// The real machine's check 22: ssh reaches a fork through its guest, as the Mac does, by a
// ProxyCommand of fork exec's nc. The runner stands for the Mac, by a key that main and the fork
// let in. Then check 20's stop of the fork, by the host's command, once the ssh cases' execs have
// ended.

const (
	// mainAddress is main's address in the host's slot, where the host's ssh jumps.
	mainAddress = "10.99.2.10"
	// tunnelPort is the local port of ssh -L.
	tunnelPort = "127.0.0.1:47022"
	// tunnelBound bounds the wait for the tunnel's banner.
	tunnelBound = 10 * time.Second
	// execsBound bounds the wait for the ssh cases' execs to end. As an ssh ends, main's sshd
	// closes its ProxyCommand's streams. nc in the fork ends on its stdin's end, which takes a
	// moment to pass through fork exec and the service. A stop refuses a fork that runs a command,
	// with exit 4.
	execsBound = 30 * time.Second
)

// forkSSH lets a key made here in to main and to the fork. It logs in to the fork through main,
// forwards a local port to the fork's sshd, then stops the fork.
func forkSSH(t *testing.T, fork string) {
	t.Helper()
	ctx := t.Context()
	dir := t.TempDir()
	key, known := filepath.Join(dir, "key"), filepath.Join(dir, "known_hosts")
	halt(t, e2e.Run(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "ws-check-22", "-f", key).Exits(0))
	pub, err := os.ReadFile(key + ".pub") //nolint:gosec // the key that the case made
	halt(t, err)
	held, err := text(ctx, inMain("cat", "/root/.ssh/authorized_keys")...)
	halt(t, err)
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
		_ = e2e.Cmd{Args: inMain("sh", "-c", "cat >/root/.ssh/authorized_keys"), Stdin: strings.NewReader(held + "\n")}.Run(ctx)
	})
	plant := []string{"sh", "-c", "cat >>/root/.ssh/authorized_keys"}
	halt(t, e2e.Cmd{Args: inMain(plant...), Stdin: strings.NewReader(string(pub))}.Run(ctx).Exits(0))
	halt(t, e2e.Cmd{Args: forkExecArgs(fork, plant...), Bound: boot, Stdin: strings.NewReader(string(pub))}.Run(ctx).Exits(0))
	login := []string{"-i", key, "-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes", "-o", "ConnectTimeout=15",
		"-o", "StrictHostKeyChecking=accept-new", "-o", "UserKnownHostsFile=" + known}
	through := append(append([]string{"ssh"}, login...), "-o",
		"ProxyCommand=ssh "+strings.Join(login, " ")+" -l root "+mainAddress+" "+ws+" ubuntu guest fork exec "+fork+
			" -- nc 127.0.0.1 22", "-l", "root")
	e2e.Check(t, "22 ssh reaches "+fork+" through main", printing(fork, append(through, fork, "hostname")...))
	e2e.Check(t, "22 ssh -L reaches the sshd of "+fork, func(ctx context.Context) error {
		return tunnel(ctx, append(through, "-N", "-o", "ExitOnForwardFailure=yes", "-L", tunnelPort+":127.0.0.1:22", fork))
	})
	e2e.Must(t, "20 a stop of "+fork, func(ctx context.Context) error {
		return e2e.Poll(ctx, execsBound, e2e.Step, ran(ws, "ubuntu", "host", "forks", "stop", fork))
	})
}

// tunnel runs ssh -L and holds where its local port answers with sshd's banner within its bound.
// ssh accepts on the port before it opens the channel to the fork, so a bare connect proves no
// forward. The port must be free first, as another listener on it would answer for ssh.
func tunnel(ctx context.Context, args []string) error {
	if conn, err := net.DialTimeout("tcp", tunnelPort, 2*time.Second); err == nil {
		_ = conn.Close()
		return fmt.Errorf("%s has a listener before ssh starts", tunnelPort)
	}
	running, stop := context.WithCancel(ctx)
	done := make(chan e2e.Result, 1)
	go func() { done <- e2e.Cmd{Args: args, Bound: time.Minute}.Run(running) }()
	err := e2e.Poll(ctx, tunnelBound, e2e.Step, func(context.Context) error {
		got, err := greeting(tunnelPort)
		if err != nil {
			return err
		}
		return e2e.Equal(got, "SSH-")
	})
	stop()
	<-done
	return err
}

// greeting gives the first 4 bytes that the TCP address sends, as sshd's banner starts.
func greeting(address string) (string, error) {
	conn, err := net.DialTimeout("tcp", address, 2*time.Second)
	if err != nil {
		return "", err
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		return "", err
	}
	got := make([]byte, 4)
	n, err := io.ReadFull(conn, got)
	if err != nil && n == 0 {
		return "", err
	}
	return string(got[:n]), nil
}
