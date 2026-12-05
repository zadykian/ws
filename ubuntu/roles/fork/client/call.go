// Package client is a guest's end of the fork service: it dials the socket of one handle, makes one
// call, and returns what came back. It imports the wire alone, so that no behaviour of the
// service is in it.
package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"syscall"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// ErrNoHandle is what a call wraps where the socket is missing. A guest has a host, so a guest
// without the device is a fault, never a case to skip. The host's own socket goes with the service.
var ErrNoHandle = errors.New("no fork handle")

// ErrNoService is what a call wraps where the socket is there and no service answers.
var ErrNoService = errors.New("the fork service does not answer")

// Error is a call that the service ended with a fail.
type Error struct{ Fail wire.Fail }

func (e *Error) Error() string { return e.Fail.Message }

// ExitCode is the exit code that the operation set, and 1 where it set none.
func (e *Error) ExitCode() int {
	if e.Fail.Exit == 0 {
		return 1
	}
	return e.Fail.Exit
}

// Call sends one request to the service at socket and reads its answer. Each note goes to notes as
// a line, and a reply's data is decoded into out where out is not nil. A fail is an *Error. The
// call ends where ctx does.
func Call(ctx context.Context, socket, op string, args, out any, notes io.Writer) error {
	payload, err := wire.Call(op, args)
	if err != nil {
		return err
	}
	conn, err := dial(ctx, socket)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if err := wire.WriteFrame(conn, wire.TypeRequest, payload); err != nil {
		return err
	}
	for {
		frame, err := wire.ReadFrame(conn, wire.MaxReply)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("the fork service ended the call with no answer: %w", err)
		}
		switch frame.Type {
		case wire.TypeNote:
			if notes != nil {
				_, _ = fmt.Fprintf(notes, "%s\n", frame.Payload)
			}
		case wire.TypeReply:
			return decodeReply(frame.Payload, out)
		case wire.TypeFail:
			var f wire.Fail
			if err := wire.Decode(frame.Payload, &f); err != nil {
				return fmt.Errorf("the fork service's fail does not read: %w", err)
			}
			return &Error{Fail: f}
		default:
			return fmt.Errorf("the fork service sent a frame of type %d, which this ws does not know: the host and the guest run two builds", frame.Type)
		}
	}
}

// dial connects to the service at socket, and names a missing handle or a service that does not
// answer.
func dial(ctx context.Context, socket string) (net.Conn, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", socket)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("%w: %s is missing: ws-forks.service is stopped, or the guest lost its device fork, so set the host up again", ErrNoHandle, socket)
	case errors.Is(err, syscall.ECONNREFUSED):
		return nil, fmt.Errorf("%w: nothing listens at %s: ws-forks.service is down on the host, or the guest's proxy to it is", ErrNoService, socket)
	}
	return conn, err
}

// decodeReply reads a reply's data into out.
func decodeReply(payload []byte, out any) error {
	var r wire.Reply
	if err := wire.Decode(payload, &r); err != nil {
		return fmt.Errorf("the fork service's reply does not read: %w", err)
	}
	if out == nil {
		return nil
	}
	if err := wire.Decode(r.Data, out); err != nil {
		return fmt.Errorf("the fork service's reply does not read, as the host and the guest run two builds: %w", err)
	}
	return nil
}
