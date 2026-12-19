package client

import (
	"context"
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// ErrCallerGone is what Run returns where its stdout's reader went, as at an ssh's end. The call
// ends, and the service ends the command, as sshd ends a session's.
var ErrCallerGone = errors.New("the caller of the exec went")

// watchCaller ends the call by gone where fd, the client's stdout, hangs up: a pipe with no reader
// shows POLLERR, and a unix socket or a terminal POLLHUP. A file, or a TCP socket whose peer
// closed, shows neither. stop ends the watch by a pipe's close, and returns once it has.
func watchCaller(fd uintptr, gone context.CancelCauseFunc) (stop func(), err error) {
	wake, woken, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		fds := []unix.PollFd{
			{Fd: int32(fd)}, //nolint:gosec // a descriptor fits in an int32, as poll(2) takes it
			{Fd: int32(wake.Fd()), Events: unix.POLLIN}, //nolint:gosec // a descriptor fits in an int32, as poll(2) takes it
		}
		for {
			_, err := unix.Poll(fds, -1)
			if errors.Is(err, unix.EINTR) {
				continue
			}
			if err == nil && fds[1].Revents == 0 && fds[0].Revents&(unix.POLLERR|unix.POLLHUP) != 0 {
				gone(ErrCallerGone)
			}
			return
		}
	}()
	return func() {
		_ = woken.Close()
		<-done
		_ = wake.Close()
	}, nil
}
