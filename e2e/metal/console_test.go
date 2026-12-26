package metal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// keyGap is the time between two typed bytes, as the firmware's serial port drops a fast one's.
	keyGap = 20 * time.Millisecond
	// logLines is how many of a console's last lines a failure prints.
	logLines = 1500
)

// console is a terminal of the machine, over the socket that QEMU serves. It reads from the
// machine's start, as QEMU drops what the machine writes while nothing is connected.
type console struct {
	name string
	conn net.Conn
	mu   sync.Mutex
	text []byte
	// gone is set once QEMU closed the socket.
	gone bool
	// seen is where the next expect starts to look.
	seen int
	// typed counts the commands that run typed.
	typed int
}

// dial connects to the socket that QEMU makes as it starts.
func dial(ctx context.Context, name, socket string) (*console, error) {
	c := &console{name: name}
	err := e2e.Poll(ctx, e2e.Bound, keyGap, func(ctx context.Context) error {
		var err error
		c.conn, err = new(net.Dialer).DialContext(ctx, "unix", socket)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("the console %s: %w", name, err)
	}
	go func() {
		part := make([]byte, 4096)
		for {
			n, err := c.conn.Read(part)
			c.mu.Lock()
			c.text, c.gone = append(c.text, part[:n]...), err != nil
			c.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return c, nil
}

// since gives what the console showed from the offset at, as plain text, and the offset of its end.
func (c *console) since(at int) (string, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return plain(string(c.text[at:])), len(c.text)
}

// send types the text, a byte at a time.
func (c *console) send(ctx context.Context, text string) error {
	for i := range len(text) {
		if _, err := c.conn.Write([]byte{text[i]}); err != nil {
			return fmt.Errorf("the console %s: %w", c.name, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(keyGap):
		}
	}
	return nil
}

// expect waits until the console shows want past the last expect's end, and gives the text so far. It
// fails at once where QEMU ended.
func (c *console) expect(ctx context.Context, bound time.Duration, want string) (string, error) {
	var text string
	var dead error
	err := e2e.Poll(ctx, bound, 10*keyGap, func(context.Context) error {
		c.mu.Lock()
		gone := c.gone
		c.mu.Unlock()
		var end int
		if text, end = c.since(c.seen); strings.Contains(text, want) {
			c.seen = end
			return nil
		}
		err := fmt.Errorf("the console %s shows no %q, but:\n%s", c.name, want, last(text, 20))
		if gone {
			dead = fmt.Errorf("QEMU ended: %w", err)
			return nil
		}
		return err
	})
	return text, errors.Join(err, dead)
}

// run runs the command in the console's shell, and gives what the console showed. The shell counts
// the end's mark itself, so the command's echo is no end. The mark holds the run's number, so a late
// mark of a run that hit its bound ends no other.
func (c *console) run(ctx context.Context, bound time.Duration, command string) (string, error) {
	c.typed++
	if err := c.send(ctx, fmt.Sprintf("%s; echo end-$((40+2))-%d\r", command, c.typed)); err != nil {
		return "", err
	}
	return c.expect(ctx, bound, fmt.Sprintf("end-42-%d", c.typed))
}

// moves matches a terminal's move of the cursor to a place, which starts a line of its own.
var moves = regexp.MustCompile(`\x1b\[[0-9;]*[Hf]|\r`)

// escapes matches a terminal's other escapes, and each control character but a tab and a newline.
var escapes = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)|` +
	`\x1b[()][0-9A-Za-z]|\x1b[=>0-9A-Za-z]|[\x00-\x08\x0b-\x1f\x7f]`)

// plain gives the text of a screen's bytes, without the blank lines and the repeats of a redraw.
func plain(text string) string {
	text = escapes.ReplaceAllString(moves.ReplaceAllString(text, "\n"), "")
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimRight(line, " \t"); line != "" && (len(lines) == 0 || lines[len(lines)-1] != line) {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// last gives the last n lines of the text.
func last(text string, n int) string {
	lines := strings.Split(text, "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}

// TestConsoleRun wants a run to wait for its own command, where the shell started after an earlier
// run hit its bound. The shell is a real one, behind a socket as QEMU's console is.
func TestConsoleRun(t *testing.T) {
	t.Parallel()
	socket := filepath.Join(t.TempDir(), "s")
	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", socket)
	e2e.Fatal(t, err)
	c, err := dial(t.Context(), "test", socket)
	e2e.Fatal(t, err)
	t.Cleanup(func() { _ = c.conn.Close() })
	peer, err := listener.Accept()
	e2e.Fatal(t, errors.Join(err, listener.Close()))

	if _, err := c.run(t.Context(), keyGap, "true"); !errors.Is(err, e2e.ErrBound) {
		t.Errorf("a run with no shell gives %v, want its bound", err)
	}
	shell := exec.Command("sh")
	shell.Stdout = peer
	input, err := shell.StdinPipe()
	e2e.Fatal(t, errors.Join(err, shell.Start()))
	t.Cleanup(func() { _ = errors.Join(c.conn.Close(), shell.Wait(), peer.Close()) })
	go func() {
		// A terminal gives its shell a typed return as a newline.
		key := make([]byte, 1)
		for {
			if _, err := peer.Read(key); err != nil {
				_ = input.Close()
				return
			}
			_, _ = input.Write(bytes.ReplaceAll(key, []byte("\r"), []byte("\n")))
		}
	}()
	text, err := c.run(t.Context(), e2e.Bound, "sleep 1; echo own-$((1+1))")
	if want := "end-42-1\nown-2\nend-42-2"; err != nil || text != want {
		t.Errorf("got %q, %v, want %q", text, err, want)
	}
}

// TestPlain wants a screen's words in lines, as expect looks for them.
func TestPlain(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, text, want string }{
		{"a menu that the firmware draws", "\x1b[2J\x1b[01;01H\x1b[0m\x1b[37m\x1b[40m   GNU GRUB  version 2.14\x1b[03;01H*Try", "   GNU GRUB  version 2.14\n*Try"},
		{"a redraw", "a 1%\r\na 1%\r\n\r\na 2%\r", "a 1%\na 2%"},
		{"a shell's prompt", "\x1b]0;root@metal\x07\x1b[?2004hroot@metal:~# \x1b(B", "root@metal:~#"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := plain(c.text); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
