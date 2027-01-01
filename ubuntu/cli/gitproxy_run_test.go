package cli

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// The server closes a keep-alive connection once it idles, so that a guest holds no number of them
// open, each with its goroutine and file.
func TestGitProxyRunClosesAnIdleConnection(t *testing.T) {
	t.Parallel()
	l, err := net.Listen("unix", filepath.Join(t.TempDir(), "git-proxy-gh.sock"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	go func() {
		done <- gitProxyRun(ctx, []served{{l, h}}, 100*time.Millisecond, 10*time.Second, func(string) {})
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("run = %v, want nil once it stops", err)
		}
	}()
	c, err := net.Dial("unix", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	r := bufio.NewReader(c)
	if _, err := io.WriteString(c, "GET / HTTP/1.1\r\nHost: api.github.com\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	res, err := http.ReadResponse(r, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, res.Body)
	_ = res.Body.Close()
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := r.ReadByte(); !errors.Is(err, io.EOF) {
		t.Errorf("an idle connection's read = %v, want EOF as the server closes it", err)
	}
}

// holdOneCall runs gitProxyRun with grace on two sockets, the first of which holds a call open, and
// stops it. second is the other socket, whose calls nothing holds. release ends the held call, and
// held gives its status, or 0 where the connection ended. done is what the run returned.
func holdOneCall(t *testing.T, grace time.Duration, log func(string)) (second string, release func(), held <-chan int, done <-chan error) {
	t.Helper()
	dir := t.TempDir()
	entered, free := make(chan struct{}), make(chan struct{})
	release = sync.OnceFunc(func() { close(free) })
	t.Cleanup(release)
	all := make([]served, 2)
	for i, h := range []http.HandlerFunc{func(http.ResponseWriter, *http.Request) { close(entered); <-free },
		func(http.ResponseWriter, *http.Request) {}} {
		l, err := net.Listen("unix", filepath.Join(dir, strconv.Itoa(i)))
		if err != nil {
			t.Fatal(err)
		}
		all[i] = served{l, h}
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	ran, status := make(chan error, 1), make(chan int, 1)
	go func() { ran <- gitProxyRun(ctx, all, time.Minute, grace, log) }()
	conn, err := net.Dial("unix", all[0].l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	if _, err := io.WriteString(conn, "GET / HTTP/1.1\r\nHost: api.github.com\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	go func() {
		res, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			status <- 0
			return
		}
		_ = res.Body.Close()
		status <- res.StatusCode
	}()
	<-entered
	cancel()
	return all[1].l.Addr().String(), release, status, ran
}

// A stop shuts every socket at once, so that a call held open by one guest keeps no other guest's
// new call on the process that ends. The held call still gets its answer.
func TestGitProxyRunTakesNoCallOnceItStops(t *testing.T) {
	t.Parallel()
	second, release, held, done := holdOneCall(t, 20*time.Second, func(line string) { t.Errorf("the log takes %q", line) })
	shut := false
	for end := time.Now().Add(5 * time.Second); !shut && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		conn, err := net.Dial("unix", second)
		if shut = err != nil; !shut {
			_ = conn.Close()
		}
	}
	if !shut {
		t.Error("the second socket takes calls 5 s after the stop, while the first holds one")
	}
	release()
	if got := <-held; got != http.StatusOK {
		t.Errorf("the held call's status = %d, want 200", got)
	}
	if err := <-done; err != nil {
		t.Errorf("run = %v, want nil once the held call ends", err)
	}
}

// A call that outlasts the grace is cut with a line of the journal. The run ends with no error, as
// OnFailure= would send a planned restart to the bot.
func TestGitProxyRunCutsALateCallWithNoError(t *testing.T) {
	t.Parallel()
	var lines []string
	_, _, _, done := holdOneCall(t, 50*time.Millisecond, func(line string) { lines = append(lines, line) })
	if err := <-done; err != nil {
		t.Errorf("run = %v, want nil after the grace", err)
	}
	if len(lines) != 1 || !strings.Contains(lines[0], "after 50ms") {
		t.Errorf("the log takes %q, want one line that names the 50ms", lines)
	}
}
