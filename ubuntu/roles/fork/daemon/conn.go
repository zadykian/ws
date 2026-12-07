package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// handle runs one call on conn, as caller, and closes it. A connection that sends no request in time,
// or one that is too long or cut, is closed with no answer.
func (s *Service) handle(conn net.Conn, caller Caller) {
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(s.base, func() { _ = conn.Close() })
	defer stop()
	_ = conn.SetReadDeadline(time.Now().Add(s.FirstFrame))
	frame, err := wire.ReadFrame(conn, wire.MaxRequest)
	if err != nil {
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	data, err := s.dispatch(conn, caller, frame)
	var out wire.Fail
	switch {
	case err == nil:
		payload, merr := json.Marshal(wire.Reply{Data: data})
		if merr == nil {
			_ = s.send(conn, wire.TypeReply, payload)
			return
		}
		out = fail("internal", exitSoftware, "the reply does not marshal")
	case errors.As(err, &out):
	default:
		s.Log(fmt.Sprintf("fork: %s: %v", caller.label(), err))
		out = fail("internal", exitSoftware, "the service failed: its journal says why")
	}
	payload, _ := json.Marshal(out)
	_ = s.send(conn, wire.TypeFail, payload)
}

// send writes a frame to conn, which the client has WriteWait to take. The wait starts at each
// frame, as an operation may run longer than it before its reply.
func (s *Service) send(conn net.Conn, t wire.Type, payload []byte) error {
	_ = conn.SetWriteDeadline(time.Now().Add(s.WriteWait))
	return wire.WriteFrame(conn, t, payload)
}

// dispatch decodes the request and runs its operation, and returns the reply's data.
func (s *Service) dispatch(conn net.Conn, caller Caller, frame wire.Frame) (json.RawMessage, error) {
	if frame.Type != wire.TypeRequest {
		return nil, fail("bad-request", exitUsage, "the first frame is no request")
	}
	var req wire.Request
	if err := wire.Decode(frame.Payload, &req); err != nil {
		return nil, fail("bad-request", exitUsage, "the request does not read: %v", err)
	}
	op, ok := find(s.ops, req.Op)
	if !ok {
		return nil, fail("unknown-op", exitUsage, "the service has no operation %q", req.Op)
	}
	tree, err := s.reader.Tree(s.base)
	if err != nil {
		return nil, err
	}
	s.Log(fmt.Sprintf("fork: %s %s", caller.label(), op.Name))
	call := &Call{Ctx: s.base, Caller: caller, Tree: tree, Svc: s, Note: func(line string) {
		_ = s.send(conn, wire.TypeNote, []byte(line))
	}}
	reply, err := op.run(call, req.Args)
	if err != nil {
		return nil, err
	}
	return json.Marshal(reply)
}
