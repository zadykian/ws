package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// handle runs one call on conn, as caller, and closes it. A connection that sends no request in
// time, or one that is too long or cut, is closed with no answer. The call ends where the client
// closes.
func (s *Service) handle(conn net.Conn, caller Caller) {
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithCancel(s.base)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	_ = conn.SetReadDeadline(time.Now().Add(s.FirstFrame))
	frame, err := wire.ReadFrame(conn, wire.MaxRequest)
	if err != nil {
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	p := &peer{conn: conn, wait: s.WriteWait}
	data, err := s.dispatch(ctx, cancel, p, caller, frame)
	var out wire.Fail
	switch {
	case err == nil:
		payload, merr := json.Marshal(wire.Reply{Data: data})
		if merr == nil {
			_ = p.send(wire.TypeReply, payload)
			return
		}
		out = fail("internal", wire.ExitSoftware, "the reply does not marshal")
	case errors.As(err, &out):
	default:
		s.Log(fmt.Sprintf("fork: %s: %v", caller.label(), err))
		out = fail("internal", wire.ExitSoftware, "the service failed: its journal says why")
	}
	payload, _ := json.Marshal(out)
	_ = p.send(wire.TypeFail, payload)
}

// peer writes a call's frames, one at a time, as an exec's streams and its notes share the
// connection.
type peer struct {
	mu   sync.Mutex
	conn net.Conn
	// wait is how long the client has to take a reply, a fail or a note, from each frame.
	wait time.Duration
}

// send writes a frame that the client has the wait to take. The wait starts at each frame, as an
// operation may run longer than it before its reply.
func (p *peer) send(t wire.Type, payload []byte) error { return p.write(t, payload, p.wait) }

// stream writes a frame of a command's bytes, which the client takes as it reads them. A pipe of
// the client's may hold them while its reader waits.
func (p *peer) stream(t wire.Type, payload []byte) error { return p.write(t, payload, 0) }

func (p *peer) write(t wire.Type, payload []byte, wait time.Duration) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	var deadline time.Time
	if wait > 0 {
		deadline = time.Now().Add(wait)
	}
	_ = p.conn.SetWriteDeadline(deadline)
	return wire.WriteFrame(p.conn, t, payload)
}

// dispatch decodes the request and runs its operation, and returns the reply's data. Where the
// operation does not read the connection itself, a read that ends, as the client closes, ends the
// call.
func (s *Service) dispatch(ctx context.Context, cancel context.CancelFunc, p *peer, caller Caller, frame wire.Frame) (json.RawMessage, error) {
	if frame.Type != wire.TypeRequest {
		return nil, fail("bad-request", wire.ExitUsage, "the first frame is no request")
	}
	var req wire.Request
	if err := wire.Decode(frame.Payload, &req); err != nil {
		return nil, fail("bad-request", wire.ExitUsage, "the request does not read: %v", err)
	}
	op, ok := find(s.ops, req.Op)
	if !ok {
		return nil, fail("unknown-op", wire.ExitUsage, "the service has no operation %q", req.Op)
	}
	if !op.Streams {
		go func() {
			_, _ = p.conn.Read(make([]byte, 1))
			cancel()
		}()
	}
	if op.Within > 0 {
		var end context.CancelFunc
		ctx, end = context.WithTimeout(ctx, op.Within)
		defer end()
	}
	var tree *Tree
	if op.needsTree {
		var err error
		if tree, err = s.reader.Tree(ctx); err != nil {
			return nil, err
		}
	}
	s.Log(fmt.Sprintf("fork: %s %s", caller.label(), op.Name))
	call := &Call{Ctx: ctx, Caller: caller, Tree: tree, Svc: s, In: p.conn, Send: p.stream, Note: func(line string) {
		_ = p.send(wire.TypeNote, []byte(line))
	}}
	reply, err := op.run(call, req.Args)
	if err != nil {
		return nil, err
	}
	return json.Marshal(reply)
}
