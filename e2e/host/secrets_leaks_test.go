package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// secretsScanBound bounds a scan of main and each command of the scan of the host's files. The
// host's took 46 seconds in main's run 50017451154, and main's 3.
const secretsScanBound = 10 * time.Minute

// leaks holds the cases that seek the values where none may be: main, its config, the host's
// files and the task's output.
func (w *secretsWork) leaks(t *testing.T) {
	t.Helper()
	// main holds no value in a file changed since start, a process's environment or command line,
	// or its journal. TestScan's mark shows that each reader sees one.
	e2e.Check(t, "main holds no value in its files, its processes or its journal", w.mainScan)
	e2e.Check(t, "15 the guest review holds no value that the host sealed", w.reviewScan)
	e2e.Check(t, "main's config holds no value", func(ctx context.Context) error {
		r := e2e.Run(ctx, "incus", "config", "show", "main", "--expanded")
		if err := secretsHidden(r); err != nil {
			return err
		}
		return secretsNone("main's config", r.Stdout, w.all())
	})
	e2e.Check(t, "no file of the host holds a value", w.hostFiles)
	e2e.Check(t, "no output of the task's holds a value", func(context.Context) error {
		return secretsNone("an output of the task's", w.out.String(), w.all())
	})
}

// mainScan runs e2e/guest's TestScan in main, the values on its standard input.
func (w *secretsWork) mainScan(ctx context.Context) error {
	since := strconv.FormatInt(w.start.Unix(), 10)
	return e2e.Cmd{
		Args: inMain(secretsInMain, "-e2e", "-test.v", "-test.run", "^TestScan$", "-test.timeout",
			secretsScanBound.String(), "-since", since),
		Bound: secretsScanBound + time.Minute,
		Stdin: strings.NewReader(strings.Join(w.all(), "\n") + "\n"),
		Show:  os.Stdout,
	}.Run(ctx).Exits(0)
}

// hostFiles seeks the values in the host's files: root's, the machine's own and ws's. Only files
// changed since start are read, as no copy is older than its value, and -a reads a binary file too.
// A file of 1 GiB or more is skipped, as -a reads ClickHouse's image as one line, and its name is
// printed. A file that is gone by the grep is no error, as a lock or a temp file may be between the
// find and the grep.
func (w *secretsWork) hostFiles(ctx context.Context) error {
	listed, skipped := filepath.Join(w.dir, "changed"), filepath.Join(w.dir, "skipped")
	r := e2e.Cmd{Args: []string{"find", "/etc", "/root", "/var/lib/ws", "/opt", "-ignore_readdir_race", "-type", "f",
		"-newerct", "@" + strconv.FormatInt(w.start.Unix(), 10),
		"(", "-size", "-1024M", "-fprint0", listed, "-o", "-fprint0", skipped, ")"}, Bound: secretsScanBound}.Run(ctx)
	if err := r.Exits(0); err != nil {
		return fmt.Errorf("find failed in the scan of the host's files: %w", err)
	}
	files, err := secretsListed(listed)
	if err != nil {
		return err
	}
	big, err := secretsListed(skipped)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(slices.Concat(files, big), func(name string) bool { return secretsHolds(name, w.values) }) {
		return errors.New("the name of a file of the host holds a value")
	}
	for _, file := range big {
		fmt.Println("skipped by the 1 GiB cap: " + file)
	}
	var leaks []string
	failed := false
	for batch := range slices.Chunk(files, 1000) {
		held, ok, err := w.grep(ctx, batch)
		if err != nil {
			return err
		}
		leaks = append(leaks, held...)
		failed = failed || !ok
	}
	if len(leaks) > 0 {
		slices.Sort(leaks)
		return fmt.Errorf("a file of the host holds a value: %s", strings.Join(slices.Compact(leaks), " "))
	}
	if failed {
		return errors.New("grep failed in the scan of the host's files")
	}
	return nil
}

// grep gives the files of the batch that hold a value, by grep with the values on its standard
// input. Where grep fails on the batch, it greps each file that still stands, and ok is false
// where one of those fails too.
func (w *secretsWork) grep(ctx context.Context, batch []string) (held []string, ok bool, err error) {
	run := func(files []string) e2e.Result {
		return e2e.Cmd{Args: slices.Concat([]string{"grep", "-aFl", "-f", "-", "--"}, files), Bound: secretsScanBound,
			Stdin: strings.NewReader(strings.Join(w.values, "\n") + "\n")}.Run(ctx)
	}
	lines := func(r e2e.Result) []string {
		return slices.DeleteFunc(strings.Split(r.Text(), "\n"), func(name string) bool { return name == "" })
	}
	r := run(batch)
	if r.Code < 0 {
		return nil, false, r.Exits(0)
	}
	held = lines(r)
	if r.Code <= 1 {
		return held, true, nil
	}
	for _, file := range batch {
		if _, err := os.Stat(file); err != nil {
			continue
		}
		r := run([]string{file})
		switch {
		case r.Code < 0:
			return nil, false, r.Exits(0)
		case r.Code == 0:
			held = append(held, lines(r)...)
		case r.Code > 1:
			return held, false, nil
		}
	}
	return held, true, nil
}

// secretsListed gives the paths of find's -fprint0 file.
func secretsListed(file string) ([]string, error) {
	data, err := os.ReadFile(file) //nolint:gosec // the test's own file
	if err != nil {
		return nil, err
	}
	var paths []string
	for path := range strings.SplitSeq(string(data), "\x00") {
		if path != "" {
			paths = append(paths, path)
		}
	}
	return paths, nil
}
