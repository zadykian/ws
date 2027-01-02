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
// let in.

const (
	// mainAddress is main's address in the host's slot, where the host's ssh jumps.
	mainAddress = "10.99.16.10"
	// tunnelPort is the local port of ssh -L.
	tunnelPort = "127.0.0.1:47022"
	// tunnelBound bounds the wait for the tunnel's banner.
	tunnelBound = 10 * time.Second
	// ncBound bounds the wait for the ProxyCommand's nc to end after its ssh. ws's client in main
	// sees its stdout's reader go, and the service ends the command (#2541).
	ncBound = 10 * time.Second
)

// forkSSH lets a key made here in to main and to the fork. It logs in to the fork through main,
// forwards a local port to the fork's sshd, and checks after each that its nc ended. The
// ProxyCommand's nc takes no -N, so that nothing but ws's client ends the chain.
func forkSSH(t *testing.T, fork string) {
	t.Helper()
	ctx := t.Context()
	dir := t.TempDir()
	key, known := filepath.Join(dir, "key"), filepath.Join(dir, "known_hosts")
	e2e.Fatal(t, e2e.Run(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "ws-check-22", "-f", key).Exits(0))
	pub, err := os.ReadFile(key + ".pub") //nolint:gosec // the key that the case made
	e2e.Fatal(t, err)
	held, err := text(ctx, inMain("cat", "/root/.ssh/authorized_keys")...)
	e2e.Fatal(t, err)
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
		_ = e2e.Cmd{Args: inMain("sh", "-c", "cat >/root/.ssh/authorized_keys"), Stdin: strings.NewReader(held + "\n")}.Run(ctx)
	})
	plant := []string{"sh", "-c", "cat >>/root/.ssh/authorized_keys"}
	e2e.Fatal(t, e2e.Cmd{Args: inMain(plant...), Stdin: strings.NewReader(string(pub))}.Run(ctx).Exits(0))
	e2e.Fatal(t, e2e.Cmd{Args: forkExecArgs(fork, plant...), Bound: boot, Stdin: strings.NewReader(string(pub))}.Run(ctx).Exits(0))
	login := []string{"-i", key, "-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes", "-o", "ConnectTimeout=15",
		"-o", "StrictHostKeyChecking=accept-new", "-o", "UserKnownHostsFile=" + known}
	through := append(append([]string{"ssh"}, login...), "-o",
		"ProxyCommand=ssh "+strings.Join(login, " ")+" -l root "+mainAddress+" "+ws+" ubuntu guest fork exec "+fork+
			" -- nc 127.0.0.1 22", "-l", "root")
	e2e.Check(t, "22 ssh reaches "+fork+" through main", printing(fork, append(through, fork, "hostname")...))
	e2e.Check(t, "22 ssh's nc ends in "+fork, ncEnds(fork))
	e2e.Check(t, "22 ssh -L reaches the sshd of "+fork, func(ctx context.Context) error {
		return tunnel(ctx, append(through, "-N", "-o", "ExitOnForwardFailure=yes", "-L", tunnelPort+":127.0.0.1:22", fork))
	})
	e2e.Check(t, "22 ssh -L's nc ends in "+fork, ncEnds(fork))
}

// ncEnds holds where the fork runs no nc within ncBound, as pgrep then exits 1.
func ncEnds(fork string) func(context.Context) error {
	return func(ctx context.Context) error {
		return e2e.Poll(ctx, ncBound, e2e.Step, func(ctx context.Context) error {
			return e2e.Run(ctx, "incus", "exec", fork, "--", "pgrep", "-x", "nc").Exits(1)
		})
	}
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
