// Package guest holds the e2e cases that run inside the guest main. CI's host job builds its test
// binary for linux/amd64, pushes it into main by incus file push, and runs it there as root.
package guest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// since bounds the scan to the files changed and the journal written since then, as no copy is
// older than its value.
var since = flag.Int64("since", 0, "a Unix time: TestScan reads what changed since then, and with 0 each file")

const (
	// scanBound bounds the find of the files and the journal's export. The whole scan took 3
	// seconds in main's run 50017451154.
	scanBound = 90 * time.Second
	// scanChunk is how much of a file a search reads at a time.
	scanChunk = 1 << 20
)

// TestScan seeks the values on standard input, one a line, in the guest: in its files, its
// processes' environments and command lines, and its journal. Its mark, in a file it plants, in a
// process's environment and in a journal line, shows that each reader sees a value. It prints the
// places alone, never a value.
//
//nolint:paralleltest // the case reads the whole guest
func TestScan(t *testing.T) {
	e2e.Gate(t)
	e2e.Check(t, "no value in the files, the environments or the journal, and the mark seen in each", scan)
}

// scan seeks the values of standard input and fails where it sees one, or where a reader misses
// its mark.
func scan(ctx context.Context) error {
	in, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	var values []string
	for line := range strings.Lines(string(in)) {
		if line = strings.TrimSuffix(line, "\n"); line != "" {
			values = append(values, line)
		}
	}
	if len(values) == 0 {
		return errors.New("no value came on standard input")
	}
	id := make([]byte, 8)
	if _, err := rand.Read(id); err != nil {
		return err
	}
	s := seeker{values: values, mark: "ws-scan-" + hex.EncodeToString(id), seen: map[string]bool{}}
	planted, err := s.plant()
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(planted) }()
	// A failed log shows as the journal's missed mark.
	_ = e2e.Run(ctx, "logger", "-t", "ws-scan", s.mark).Exits(0)
	_ = e2e.Run(ctx, "journalctl", "--sync").Exits(0)
	for _, read := range []func(context.Context) error{s.files, s.environs, s.journal} {
		if err := read(ctx); err != nil {
			return err
		}
	}
	places := slices.Sorted(maps.Keys(s.seen))
	for _, place := range places {
		fmt.Println(place)
	}
	return verdict(places, planted)
}

// seeker keeps the places where it saw a value or the mark, a line each, as "value: PLACE" or
// "control: PLACE".
type seeker struct {
	values []string
	mark   string
	seen   map[string]bool
}

// plant writes the mark to a new file of /var/tmp, which the scan of the files must see.
func (s *seeker) plant() (string, error) {
	f, err := os.CreateTemp("/var/tmp", "ws-scan.")
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(s.mark + "\n")
	return f.Name(), errors.Join(err, f.Close())
}

// patterns gives the values and the mark, the mark last.
func (s *seeker) patterns() []string {
	return append(slices.Clone(s.values), s.mark)
}

// see searches r and keeps each pattern that it holds at the place. A place whose name holds a
// value is not named.
func (s *seeker) see(place string, r io.Reader) {
	found, _ := holds(r, s.patterns(), scanChunk)
	if s.named(place) {
		place = "a place whose name holds one"
	}
	for _, i := range found {
		if i == len(s.values) {
			s.seen["control: "+place] = true
		} else {
			s.seen["value: "+place] = true
		}
	}
}

// named holds where text holds a value.
func (s *seeker) named(text string) bool {
	return slices.ContainsFunc(s.values, func(v string) bool { return strings.Contains(text, v) })
}

// files searches the regular files under 1 GiB under / and /dev/shm, past /proc, /sys and /dev.
// find's exit is not read, as a file may go between its read of a directory and its stat.
func (s *seeker) files(ctx context.Context) error {
	args := []string{"find", "/", "/dev/shm", "(", "-path", "/proc", "-o", "-path", "/sys", "-o", "-path", "/dev",
		")", "-prune", "-o", "-type", "f", "-size", "-1024M"}
	if *since != 0 {
		args = append(args, "-newerct", "@"+strconv.FormatInt(*since, 10))
	}
	r := e2e.Cmd{Args: append(args, "-print0"), Bound: scanBound}.Run(ctx)
	if err := r.Exits(0); errors.Is(err, e2e.ErrBound) {
		return err
	}
	for path := range strings.SplitSeq(strings.TrimSuffix(r.Stdout, "\x00"), "\x00") {
		if path == "" {
			continue
		}
		if s.named(path) {
			s.seen["value: a file's name"] = true
		}
		f, err := os.Open(path) //nolint:gosec // a file that find listed
		if err != nil {
			continue
		}
		s.see(path, f)
		_ = f.Close()
	}
	return nil
}

// environs searches each process's environment and command line. A process of the scan's own holds
// the mark in its environment, which shows that the reader sees one.
func (s *seeker) environs(ctx context.Context) error {
	control := exec.CommandContext(ctx, "sleep", "300")
	control.Env = []string{"WS_SCAN_MARK=" + s.mark}
	if err := control.Start(); err != nil {
		return err
	}
	defer func() {
		_ = control.Process.Kill()
		_ = control.Wait()
	}()
	for _, file := range []string{"environ", "cmdline"} {
		paths, err := filepath.Glob("/proc/[0-9]*/" + file)
		if err != nil {
			return err
		}
		for _, path := range paths {
			if text, err := os.ReadFile(path); err == nil { //nolint:gosec // a file of /proc
				s.see(path, bytes.NewReader(text))
			}
		}
	}
	return nil
}

// journal searches the journal's export, which holds each field whole, compressed or not. Its exit
// is not read: an export that fails misses the mark.
func (s *seeker) journal(ctx context.Context) error {
	args := []string{"journalctl", "-o", "export", "--no-pager"}
	if *since != 0 {
		args = append(args, "--since", "@"+strconv.FormatInt(*since, 10))
	}
	r := e2e.Cmd{Args: args, Bound: scanBound}.Run(ctx)
	if err := r.Exits(0); errors.Is(err, e2e.ErrBound) {
		return err
	}
	s.see("journal", strings.NewReader(r.Stdout))
	return nil
}

// verdict fails where a place holds a value, or where a reader missed the mark: the planted file
// for the files, a process's environment, and the journal.
func verdict(places []string, planted string) error {
	var missed []string
	if !slices.Contains(places, "control: "+planted) {
		missed = append(missed, "files")
	}
	if !slices.ContainsFunc(places, func(p string) bool {
		return strings.HasPrefix(p, "control: ") && strings.HasSuffix(p, "/environ")
	}) {
		missed = append(missed, "environments")
	}
	if !slices.Contains(places, "control: journal") {
		missed = append(missed, "journal")
	}
	found := 0
	for _, p := range places {
		if strings.HasPrefix(p, "value: ") {
			found++
		}
	}
	if found == 0 && len(missed) == 0 {
		return nil
	}
	if len(missed) == 0 {
		missed = []string{"none"}
	}
	return fmt.Errorf("a value in %d place(s), and the mark missed in: %s", found, strings.Join(missed, " "))
}

// holds gives the index of each pattern that r holds. It reads r a chunk at a time, each searched
// with the last bytes of the one before, so that a pattern across two chunks is found.
func holds(r io.Reader, patterns []string, chunk int) ([]int, error) {
	longest := 0
	for _, p := range patterns {
		longest = max(longest, len(p))
	}
	found := make([]bool, len(patterns))
	buf := make([]byte, chunk)
	var tail []byte
	for {
		n, err := r.Read(buf)
		if n > 0 {
			window := slices.Concat(tail, buf[:n])
			for i, p := range patterns {
				found[i] = found[i] || bytes.Contains(window, []byte(p))
			}
			tail = slices.Clone(window[max(0, len(window)-longest+1):])
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	var at []int
	for i, f := range found {
		if f {
			at = append(at, i)
		}
	}
	return at, nil
}
