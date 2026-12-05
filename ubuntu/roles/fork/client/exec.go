package client

import (
	"context"
	"fmt"
	"io"
	"net"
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
// the command's start to its end, and restored on every path. The call ends where ctx does.
func Run(ctx context.Context, socket string, e Exec) (exit int, err error) {
	req := e.Request
	if e.Terminal != nil {
		req.TTY = true
		req.Rows, req.Cols, _ = e.Terminal.Size()
	}
	payload, err := wire.Call(wire.OpExec, req)
	if err != nil {
		return 0, err
	}
	conn, err := dial(ctx, socket)
	if err != nil {
		return 0, err
	}
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	e.Stdout, e.Stderr = orDiscard(e.Stdout), orDiscard(e.Stderr)
	s := &session{conn: conn, e: e, done: make(chan struct{})}
	defer s.end()
	if err := s.send(wire.TypeRequest, payload); err != nil {
		return 0, err
	}
	for {
		frame, err := wire.ReadFrame(conn, wire.MaxReply)
		if err != nil {
			if ctx.Err() != nil {
				return 0, ctx.Err()
			}
			return 0, fmt.Errorf("the fork service ended the call with no answer: %w", err)
		}
		done, err := s.take(frame)
		if err != nil || done {
			return s.exit, err
		}
	}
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

// orDiscard is w, or a writer that drops its bytes where w is nil.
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
		s.note(string(f.Payload))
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
	case wire.TypeFail:
		var fl wire.Fail
		if err := wire.Decode(f.Payload, &fl); err != nil {
			return true, fmt.Errorf("the fork service's fail does not read: %w", err)
		}
		return true, &Error{Fail: fl}
	}
	return true, fmt.Errorf("the fork service sent a frame of type %d, which this ws does not know: the host and the guest run two builds", f.Type)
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

// stdin sends the client's standard input as In frames, and InEnd at its end.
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

// resizes sends the terminal's size as each change comes.
func (s *session) resizes(t Terminal, changes <-chan struct{}) {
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
