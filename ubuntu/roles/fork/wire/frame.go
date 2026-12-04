// Package wire is the protocol of the fork service's socket: frames, requests and replies, with no
// behaviour. The service and the guest's command both import it, and at one build alone.
package wire

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Type is a frame's first byte. The core types are 0x00 to 0x0f. 0x10 to 0x1f are the exec's
// streams and 0x20 to 0x2f the semaphores', each range in a file of its own.
type Type uint8

// The core frames. A call is one connection: a Request, then any Note, then one Reply or one Fail.
const (
	TypeRequest Type = 0x01
	TypeReply   Type = 0x02
	TypeFail    Type = 0x03
	TypeNote    Type = 0x04
)

// The bounds of a frame's payload, in bytes.
const (
	// MaxRequest bounds the first frame of a call.
	MaxRequest = 256 << 10
	// MaxReply bounds a reply, a fail or a note that the client reads.
	MaxReply = 4 << 20
	// MaxData bounds a frame that carries bytes of a stream.
	MaxData = 32 << 10
)

// headerLen is a frame's type and its length.
const headerLen = 5

// ErrTooLong is what ReadFrame returns for a frame that claims more than its bound. It has read
// no payload.
var ErrTooLong = errors.New("the frame is longer than its bound")

// Frame is one message: its type and its payload.
type Frame struct {
	Type    Type
	Payload []byte
}

// WriteFrame writes the frame as its type, its length in four bytes, big-endian, and its payload.
func WriteFrame(w io.Writer, t Type, payload []byte) error {
	if len(payload) > MaxReply {
		return fmt.Errorf("a payload of %d bytes, over %d: %w", len(payload), MaxReply, ErrTooLong)
	}
	buf := make([]byte, headerLen, headerLen+len(payload))
	buf[0] = byte(t)
	binary.BigEndian.PutUint32(buf[1:], uint32(len(payload))) //nolint:gosec // the payload is at most MaxReply, checked above
	_, err := w.Write(append(buf, payload...))
	return err
}

// ReadFrame reads one frame whose payload holds limit bytes at most. It checks the length before it
// reads or allocates the payload, so a guest's word never sizes a buffer. It returns io.EOF where
// the stream ends before a frame, and io.ErrUnexpectedEOF where one ends inside a frame.
func ReadFrame(r io.Reader, limit int) (Frame, error) {
	var head [headerLen]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return Frame{}, err
	}
	n := binary.BigEndian.Uint32(head[1:])
	if int64(n) > int64(limit) {
		return Frame{}, fmt.Errorf("a frame of %d bytes, over %d: %w", n, limit, ErrTooLong)
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(r, payload); err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return Frame{}, err
	}
	return Frame{Type: Type(head[0]), Payload: payload}, nil
}
