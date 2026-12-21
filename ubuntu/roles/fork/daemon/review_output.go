package daemon

import "bytes"

// lineCap is how much of a line of the round's standard error a note keeps.
const lineCap = 64 << 10

// capped keeps the first max bytes written to it, and drops the rest, which over records.
type capped struct {
	buf  []byte
	max  int
	over bool
}

func (c *capped) Write(p []byte) (int, error) {
	room := max(c.max-len(c.buf), 0)
	c.buf = append(c.buf, p[:min(len(p), room)]...)
	c.over = c.over || len(p) > room
	return len(p), nil
}

// lines turns a stream into its lines, each a note. A line past lineCap is cut there, and the rest
// of it dropped.
type lines struct {
	note func(string)
	buf  []byte
	skip bool
}

func (l *lines) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		line, rest, ended := bytes.Cut(p, []byte{'\n'})
		if !l.skip {
			l.buf = append(l.buf, line[:min(len(line), lineCap-len(l.buf))]...)
			if !ended && len(l.buf) == lineCap {
				l.note(string(l.buf))
				l.buf, l.skip = l.buf[:0], true
			}
		}
		if ended {
			if !l.skip {
				l.note(string(l.buf))
			}
			l.buf, l.skip = l.buf[:0], false
		}
		p = rest
	}
	return n, nil
}

func (l *lines) flush() {
	if len(l.buf) > 0 {
		l.note(string(l.buf))
		l.buf = nil
	}
}
