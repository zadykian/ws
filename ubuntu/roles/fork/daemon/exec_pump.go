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

// inQueue bounds the client's In frames that wait on the command's read, 1 MiB at most. That is
// far above the 64 KiB pipe that incus exec's input passes through.
const inQueue = 32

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

// read relays the client's frames until its end. Stdin's bytes queue for the command's read, so
// that a size and the client's end reach it while it reads none. Past inQueue the read waits.
func (p *pump) read(c *Call, feed *io.PipeWriter, resize chan [2]uint16) {
	queue := make(chan []byte, inQueue)
	go feedIn(feed, queue)
	defer func() {
		if queue != nil {
			close(queue)
		}
	}()
	for {
		f, err := wire.ReadFrame(c.In, wire.MaxData)
		if err != nil {
			p.end(feed)
			return
		}
		switch f.Type {
		case wire.TypeIn:
			// Bytes after InEnd have no reader.
			if queue != nil {
				queue <- f.Payload
			}
		case wire.TypeInEnd:
			if queue != nil {
				close(queue)
				queue = nil
			}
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

// feedIn writes the client's bytes to the command's input, then ends it. A write after the command
// or the client fails at once, so the queue drains and the read goes on.
func feedIn(feed *io.PipeWriter, queue <-chan []byte) {
	for b := range queue {
		_, _ = feed.Write(b)
	}
	_ = feed.Close()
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
