package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"strings"
	"sync"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// Terminal is the client's terminal, where its standard input is one: the command in the fork gets
// one pseudo-terminal of its size, and its keys raw.
type Terminal interface {
	Raw() (restore func() error, err error)
	Size() (rows, cols uint16, err error)
	Resizes() (changes <-chan struct{}, stop func())
}

// Exec is one command in a fork: the request, and the client's streams. A nil Terminal runs the
// command on three streams apart.
type Exec struct {
	Request        wire.ExecRequest
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	Terminal       Terminal
}

// Run runs e at the service at socket and returns the command's exit code. The terminal is raw from
// the command's start to its end, and restored on every path. The call ends where ctx does, and
// with ErrCallerGone where Stdout's reader goes, as no write may come to show it.
func Run(ctx context.Context, socket string, e Exec) (exit int, err error) {
	if e.Terminal != nil {
		e.Request.TTY = true
		e.Request.Rows, e.Request.Cols, _ = e.Terminal.Size()
	}
	ctx, gone := context.WithCancelCause(ctx)
	defer gone(nil)
	conn, stop, err := openCall(ctx, socket, wire.OpExec, e.Request)
	if err != nil {
		return 0, err
	}
	defer func() { _ = conn.Close() }()
	defer stop()
	if f, ok := e.Stdout.(interface{ Fd() uintptr }); ok {
		unwatch, err := watchCaller(f.Fd(), gone)
		if err != nil {
			return 0, err
		}
		defer unwatch()
	}
	e.Stdout, e.Stderr = orDiscard(e.Stdout), orDiscard(e.Stderr)
	s := &session{conn: conn, e: e, done: make(chan struct{})}
	defer s.end()
	for {
		frame, err := nextFrame(ctx, conn)
		if errors.Is(context.Cause(ctx), ErrCallerGone) {
			return 0, ErrCallerGone
		}
		if err != nil {
			return 0, err
		}
		done, err := s.take(frame)
		if err != nil || done {
			return s.exit, err
		}
	}
}

// Check refuses e where Run would, as too long, so that fork run makes no fork for it. The fork's
// name may be unknown yet and the terminal may resize, so it counts the widest of each.
func (e Exec) Check() error {
	req := e.Request
	req.Name = strings.Repeat("x", max(len(req.Name), wire.MaxName))
	if e.Terminal != nil {
		req.TTY, req.Rows, req.Cols = true, math.MaxUint16, math.MaxUint16
	}
	_, err := request(wire.OpExec, req)
	return err
}

// session is an exec in flight: its connection, whose frames go one at a time under wmu, and what
// it set up, under mu. A write that the service does not take yet holds no read of its frames.
type session struct {
	conn    net.Conn
	e       Exec
	wmu     sync.Mutex
	mu      sync.Mutex
	exit    int
	restore func() error
	stop    func()
	done    chan struct{}
	ended   bool
}

func orDiscard(w io.Writer) io.Writer {
	if w == nil {
		return io.Discard
	}
	return w
}

// take handles one frame of the service's, and reports whether the call is over.
func (s *session) take(f wire.Frame) (bool, error) {
	switch f.Type {
	case wire.TypeStarted:
		return false, s.started()
	case wire.TypeOut:
		_, err := s.e.Stdout.Write(f.Payload)
		return false, err
	case wire.TypeErr:
		_, err := s.e.Stderr.Write(f.Payload)
		return false, err
	case wire.TypeNote:
		s.note(wire.Printable(string(f.Payload)))
		return false, nil
	case wire.TypeEnded:
		s.end()
		return false, nil
	case wire.TypeReply:
		s.end()
		var out wire.ExecReply
		if err := decodeReply(f.Payload, &out); err != nil {
			return true, err
		}
		s.exit = out.Exit
		return true, nil
	}
	return true, frameError(f)
}

// started sets the terminal raw, as the command now takes its keys, and starts the copy of stdin
// and of the terminal's sizes.
func (s *session) started() error {
	if t := s.e.Terminal; t != nil {
		restore, err := t.Raw()
		if err != nil {
			return fmt.Errorf("set the terminal raw: %w", err)
		}
		changes, stop := t.Resizes()
		s.mu.Lock()
		s.restore, s.stop = restore, stop
		s.mu.Unlock()
		go s.resizes(t, changes)
	}
	go s.stdin()
	return nil
}

func (s *session) stdin() {
	if s.e.Stdin == nil {
		_ = s.send(wire.TypeInEnd, nil)
		return
	}
	buf := make([]byte, wire.MaxData)
	for {
		n, err := s.e.Stdin.Read(buf)
		if n > 0 && s.send(wire.TypeIn, buf[:n]) != nil {
			return
		}
		if err != nil {
			_ = s.send(wire.TypeInEnd, nil)
			return
		}
	}
}

// resizes sends the terminal's size as each change comes. A resize while the fork booted came
// before Resizes subscribed, so a size other than the request's goes first.
func (s *session) resizes(t Terminal, changes <-chan struct{}) {
	if rows, cols, err := t.Size(); err == nil && (rows != s.e.Request.Rows || cols != s.e.Request.Cols) {
		if s.send(wire.TypeSize, wire.SizePayload(rows, cols)) != nil {
			return
		}
	}
	for {
		select {
		case <-changes:
		case <-s.done:
			return
		}
		rows, cols, err := t.Size()
		if err == nil && s.send(wire.TypeSize, wire.SizePayload(rows, cols)) != nil {
			return
		}
	}
}

// note writes the service's line on stderr, on a line of its own where the terminal is raw.
func (s *session) note(line string) {
	s.mu.Lock()
	raw := s.restore != nil
	s.mu.Unlock()
	end := "\n"
	if raw {
		end = "\r\n"
	}
	_, _ = io.WriteString(s.e.Stderr, line+end)
}

func (s *session) send(t wire.Type, payload []byte) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	return wire.WriteFrame(s.conn, t, payload)
}

// end restores the terminal and stops its sizes, once.
func (s *session) end() {
	s.mu.Lock()
	restore, stop := s.restore, s.stop
	s.restore, s.stop = nil, nil
	if !s.ended {
		s.ended = true
		close(s.done)
	}
	s.mu.Unlock()
	if stop != nil {
		stop()
	}
	if restore != nil {
		_ = restore()
	}
}
