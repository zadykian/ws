//go:build linux

package local

import (
	"context"
	"io"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/zadykian/ws/engine/core/effect"
)

// streamTTY runs cmd on the slave of a new pseudo-terminal, as its session's controlling terminal,
// and copies the master's bytes both ways. Each size of spec's TTY reaches the command as SIGWINCH.
func streamTTY(ctx context.Context, cmd *exec.Cmd, spec effect.StreamSpec) (int, error) {
	master, slave, err := openPTY()
	if err != nil {
		return -1, err
	}
	defer func() { _ = master.Close() }()
	if err := setSize(master, spec.TTY.Rows, spec.TTY.Cols); err != nil {
		_ = slave.Close()
		return -1, err
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	err = cmd.Start()
	_ = slave.Close()
	if err != nil {
		return -1, commandError(cmd, err)
	}
	out := make(chan struct{})
	go func() {
		defer close(out)
		w := spec.Stdout
		if w == nil {
			w = io.Discard
		}
		_, _ = io.Copy(w, master)
	}()
	if spec.Stdin != nil {
		go func() { _, _ = io.Copy(master, spec.Stdin) }()
	}
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case size, ok := <-spec.TTY.Resize:
				if !ok {
					return
				}
				_ = setSize(master, size[0], size[1])
			case <-stop:
				return
			}
		}
	}()
	err = cmd.Wait()
	close(stop)
	// A process that the command left may hold the slave, so the master never reads its end.
	select {
	case <-out:
	case <-time.After(killGrace):
	}
	_ = master.Close()
	<-out
	return exitOf(ctx, cmd, err)
}

// openPTY opens a new pseudo-terminal's master and its slave, neither of which becomes ws's own
// controlling terminal. The master stays in Go's poller, so that its Close ends a read.
func openPTY() (master, slave *os.File, err error) {
	master, err = os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, err
	}
	var n int
	err = control(master, func(fd int) error {
		if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
			return err
		}
		var err error
		n, err = unix.IoctlGetInt(fd, unix.TIOCGPTN)
		return err
	})
	if err == nil {
		slave, err = os.OpenFile("/dev/pts/"+strconv.Itoa(n), os.O_RDWR|syscall.O_NOCTTY, 0)
	}
	if err != nil {
		_ = master.Close()
		return nil, nil, err
	}
	return master, slave, nil
}

// setSize sets the terminal's rows and columns, which sends its foreground group SIGWINCH.
func setSize(f *os.File, rows, cols uint16) error {
	return control(f, func(fd int) error {
		return unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, &unix.Winsize{Row: rows, Col: cols})
	})
}

// control runs do on the file's descriptor, which Fd would take out of the poller.
func control(f *os.File, do func(fd int) error) error {
	raw, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var inner error
	if err := raw.Control(func(fd uintptr) { inner = do(int(fd)) }); err != nil {
		return err
	}
	return inner
}
