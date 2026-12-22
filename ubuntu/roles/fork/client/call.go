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

// ErrNoAnswer is what a call wraps where the service ends it with no reply, as a restart does.
var ErrNoAnswer = errors.New("the fork service ended the call with no answer")

// Error is a call that the service ended with a fail, or one that the client refused unsent.
type Error struct{ Fail wire.Fail }

func (e *Error) Error() string { return e.Fail.Message }

// ExitCode is the exit code that the operation set, and 1 where it set none.
func (e *Error) ExitCode() int {
	if e.Fail.Exit == 0 {
		return 1
	}
	return e.Fail.Exit
}

// Gone reports whether err says that the fork is not there, as one that went since a list named it.
func Gone(err error) bool {
	var fail *Error
	return errors.As(err, &fail) && fail.Fail.Code == wire.CodeNotFound
}

// Call sends one request to the service at socket and reads its answer. Each note goes to notes as
// a line, and a reply's data is decoded into out where out is not nil. A fail is an *Error. The
// call ends where ctx does.
func Call(ctx context.Context, socket, op string, args, out any, notes io.Writer) error {
	conn, stop, err := openCall(ctx, socket, op, args)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	defer stop()
	for {
		frame, err := nextFrame(ctx, conn)
		if err != nil {
			return err
		}
		switch frame.Type {
		case wire.TypeNote:
			if notes != nil {
				_, _ = fmt.Fprintf(notes, "%s\n", wire.Printable(string(frame.Payload)))
			}
		case wire.TypeReply:
			return decodeReply(frame.Payload, out)
		default:
			return frameError(frame)
		}
	}
}

// call makes one call of op, as Call does, and returns the reply's data as R.
func call[R any](ctx context.Context, socket, op string, args any, notes io.Writer) (R, error) {
	var reply R
	err := Call(ctx, socket, op, args, &reply, notes)
	return reply, err
}

// openCall dials the socket and sends the request of op. The connection closes where ctx ends,
// until the caller calls stop. The caller closes the connection.
func openCall(ctx context.Context, socket, op string, args any) (conn net.Conn, stop func() bool, err error) {
	payload, err := request(op, args)
	if err != nil {
		return nil, nil, err
	}
	conn, err = dial(ctx, socket)
	if err != nil {
		return nil, nil, err
	}
	stop = context.AfterFunc(ctx, func() { _ = conn.Close() })
	if err := wire.WriteFrame(conn, wire.TypeRequest, payload); err != nil {
		stop()
		_ = conn.Close()
		return nil, nil, err
	}
	return conn, stop, nil
}

// request is the payload of op's first frame. The service closes a call unread where that frame is
// past wire.MaxRequest, which the client would see as a broken pipe, so the client refuses it.
func request(op string, args any) ([]byte, error) {
	payload, err := wire.Call(op, args)
	if err != nil {
		return nil, err
	}
	if len(payload) > wire.MaxRequest {
		return nil, &Error{Fail: wire.Fail{Code: "bad-request", Exit: wire.ExitUsage, Message: fmt.Sprintf(
			"the request of %s is %d bytes, over the %d that the fork service reads", op, len(payload), wire.MaxRequest)}}
	}
	return payload, nil
}

// nextFrame reads the service's next frame. Where ctx ended, its error is the one that returns.
func nextFrame(ctx context.Context, conn io.Reader) (wire.Frame, error) {
	frame, err := wire.ReadFrame(conn, wire.MaxReply)
	if err == nil {
		return frame, nil
	}
	if ctx.Err() != nil {
		return frame, ctx.Err()
	}
	return frame, fmt.Errorf("%w: %w", ErrNoAnswer, err)
}

// frameError is the error of a frame that ends a call and is no reply: a fail, or a type this ws
// does not know.
func frameError(f wire.Frame) error {
	if f.Type != wire.TypeFail {
		return fmt.Errorf("the fork service sent a frame of type %d, which this ws does not know, as the host runs another build", f.Type)
	}
	var fail wire.Fail
	if err := wire.Decode(f.Payload, &fail); err != nil {
		return fmt.Errorf("the fork service's fail does not read: %w", err)
	}
	return &Error{Fail: fail}
}

// dial connects to the service at socket, and names a missing handle or a service that does not
// answer.
func dial(ctx context.Context, socket string) (net.Conn, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", socket)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("%w: %s is missing: ws-forks.service is stopped, or the guest lost its device fork: run ws ubuntu host setup", ErrNoHandle, socket)
	case errors.Is(err, syscall.ECONNREFUSED):
		return nil, fmt.Errorf("%w: nothing listens at %s: the host's ws-forks.service or the guest's proxy to it stopped", ErrNoService, socket)
	}
	return conn, err
}

func decodeReply(payload []byte, out any) error {
	var r wire.Reply
	if err := wire.Decode(payload, &r); err != nil {
		return fmt.Errorf("the fork service's reply does not read: %w", err)
	}
	if out == nil {
		return nil
	}
	if err := wire.Decode(r.Data, out); err != nil {
		return fmt.Errorf("the fork service's reply does not read, as the host runs another build: %w", err)
	}
	return nil
}
