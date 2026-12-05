package daemon

import (
	"context"
	"errors"
	"io"
	"sync/atomic"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// pump carries an exec's frames: the client's In, InEnd and Size to the command, and the command's
// bytes back as Out and Err. A client that closes, or sends a frame of no exec's, ends the command.
type pump struct {
	spec   effect.StreamSpec
	in     *io.PipeReader
	ended  atomic.Bool
	cancel context.CancelFunc
}

// newPump starts reading the client's frames, for a command whose context cancel ends.
func newPump(c *Call, args wire.ExecRequest, cancel context.CancelFunc) *pump {
	in, feed := io.Pipe()
	p := &pump{in: in, cancel: cancel}
	p.spec = effect.StreamSpec{Stdin: in, Stdout: &frames{c: c, t: wire.TypeOut, p: p}}
	var resize chan [2]uint16
	if args.TTY {
		resize = make(chan [2]uint16, 1)
		p.spec.TTY = &effect.TTY{Rows: args.Rows, Cols: args.Cols, Resize: resize}
	} else {
		p.spec.Stderr = &frames{c: c, t: wire.TypeErr, p: p}
	}
	go p.read(c, feed, resize)
	return p
}

// read relays the client's frames until its end. Stdin's bytes wait on the command's read of them.
func (p *pump) read(c *Call, feed *io.PipeWriter, resize chan [2]uint16) {
	for {
		f, err := wire.ReadFrame(c.In, wire.MaxData)
		if err != nil {
			p.end(feed)
			return
		}
		switch f.Type {
		case wire.TypeIn:
			// A write after InEnd, or after the command, fails: the bytes have no reader.
			_, _ = feed.Write(f.Payload)
		case wire.TypeInEnd:
			_ = feed.Close()
		case wire.TypeSize:
			rows, cols, err := wire.ParseSize(f.Payload)
			if err != nil || resize == nil {
				continue
			}
			// The newest size replaces one that the terminal has not taken yet.
			select {
			case <-resize:
			default:
			}
			resize <- [2]uint16{rows, cols}
		default:
			p.end(feed)
			return
		}
	}
}

// end cancels the command, as the client is gone.
func (p *pump) end(feed *io.PipeWriter) {
	p.ended.Store(true)
	_ = feed.CloseWithError(io.ErrClosedPipe)
	p.cancel()
}

// gone reports that the client closed, or broke the protocol, before the command ended.
func (p *pump) gone() bool { return p.ended.Load() }

// close ends the command's standard input once the command is over. A write of the client's bytes
// then fails, and the reader goes on to the client's end.
func (p *pump) close() { _ = p.in.CloseWithError(io.ErrClosedPipe) }

// frames writes a command's bytes as frames of t, MaxData each at most. A frame that the client does
// not take ends the command.
type frames struct {
	c *Call
	t wire.Type
	p *pump
}

func (w *frames) Write(b []byte) (int, error) {
	n := 0
	for len(b) > 0 {
		chunk := b[:min(len(b), wire.MaxData)]
		if err := w.c.Send(w.t, chunk); err != nil {
			w.p.ended.Store(true)
			w.p.cancel()
			return n, errors.Join(errors.New("the client takes no more of the command's bytes"), err)
		}
		n += len(chunk)
		b = b[len(chunk):]
	}
	return n, nil
}
