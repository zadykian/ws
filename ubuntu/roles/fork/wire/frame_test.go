package wire

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

func TestFrameRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	for _, f := range []Frame{{TypeRequest, []byte(`{"op":"list"}`)}, {TypeNote, nil}, {TypeReply, bytes.Repeat([]byte("x"), 70000)}} {
		if err := WriteFrame(&buf, f.Type, f.Payload); err != nil {
			t.Fatal(err)
		}
		got, err := ReadFrame(&buf, MaxReply)
		if err != nil || got.Type != f.Type || !bytes.Equal(got.Payload, f.Payload) {
			t.Errorf("round trip of %d bytes = type %d, %d bytes, %v", len(f.Payload), got.Type, len(got.Payload), err)
		}
	}
	if _, err := ReadFrame(&buf, MaxReply); !errors.Is(err, io.EOF) {
		t.Errorf("read past the last frame = %v, want io.EOF", err)
	}
}

// counting counts the bytes that a reader gives.
type counting struct {
	r io.Reader
	n int
}

func (c *counting) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

// A frame's claimed length is checked against its bound before any of its payload is read.
func TestReadFrameRefusesALongFrameBeforeReading(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteFrame(&buf, TypeRequest, bytes.Repeat([]byte("x"), 1000)); err != nil {
		t.Fatal(err)
	}
	c := &counting{r: &buf}
	if _, err := ReadFrame(c, 999); !errors.Is(err, ErrTooLong) {
		t.Fatalf("ReadFrame = %v, want ErrTooLong", err)
	}
	if c.n != headerLen {
		t.Errorf("it read %d bytes, want the header's %d alone", c.n, headerLen)
	}
	// A length of four gigabytes never allocates.
	huge := bytes.NewReader([]byte{1, 0xff, 0xff, 0xff, 0xff})
	if _, err := ReadFrame(huge, MaxRequest); !errors.Is(err, ErrTooLong) {
		t.Errorf("a 4 GiB frame = %v, want ErrTooLong", err)
	}
}

func TestReadFrameRefusesATruncatedFrame(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteFrame(&buf, TypeReply, []byte("abcdef")); err != nil {
		t.Fatal(err)
	}
	whole := buf.Bytes()
	for _, cut := range []int{2, headerLen, headerLen + 3} {
		if _, err := ReadFrame(bytes.NewReader(whole[:cut]), MaxReply); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("a frame cut at %d = %v, want io.ErrUnexpectedEOF", cut, err)
		}
	}
}
