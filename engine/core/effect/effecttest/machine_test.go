package effecttest_test

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

var (
	_ effect.Lines   = (*effecttest.Machine)(nil)
	_ effect.Streams = (*effecttest.Machine)(nil)
)

func TestMachinePassLines(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	m := effecttest.NewMachine()
	m.Results["ssh ws"] = effecttest.Result{Out: []byte("event\nlog\n\nlast"), Err: boom}
	take := func(line string) bool { return line == "event" }
	if err := m.PassLines(context.Background(), []byte("in"), take, "ssh", "ws"); !errors.Is(err, boom) {
		t.Errorf("err = %v, want the result's", err)
	}
	if want := []string{"log", "", "last"}; !slices.Equal(m.Passed, want) {
		t.Errorf("Passed = %q, want %q", m.Passed, want)
	}
	if !slices.Equal(m.Calls, []string{"run ssh ws"}) || !slices.Equal(m.Inputs, []string{"in"}) {
		t.Errorf("Calls = %q, Inputs = %q", m.Calls, m.Inputs)
	}
}

func TestMachineAfterChangesTheNextResult(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["launchctl print x"], m.Results["launchctl bootout x"] = effecttest.Result{Out: []byte("x")}, effecttest.Result{}
	m.After = map[string]map[string]effecttest.Result{"launchctl bootout x": {"launchctl print x": {Out: []byte("gone")}}}
	ctx := context.Background()
	before, _ := m.Run(ctx, "launchctl", "print", "x")
	if _, err := m.RunRoot(ctx, "launchctl", "bootout", "x"); err != nil {
		t.Fatal(err)
	}
	if after, _ := m.Run(ctx, "launchctl", "print", "x"); string(before) != "x" || string(after) != "gone" {
		t.Errorf("print = %q, then %q; want x, then gone", before, after)
	}
}

func TestMachineRootMkdirRecordsTheDirectory(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Dirs["/etc/old"] = 0o700
	for _, args := range [][]string{{"-m", "750", "/etc/new"}, {"-p", "--", "/var/x", "/etc/old"}} {
		if _, err := m.RunRoot(context.Background(), "mkdir", args...); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]effect.Attrs{"/etc/new": {Mode: 0o750}, "/var/x": {Mode: 0o755}, "/etc/old": {Mode: 0o700}} {
		if got, err := m.RootAttrs(path); err != nil || got != want {
			t.Errorf("RootAttrs(%s) = %+v, %v; want %+v", path, got, err, want)
		}
	}
}

func TestMachineReadHomeFileRefusesLinksDirectoriesAndOversize(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/h/f"] = []byte("one")
	m.Owners["/h/f"] = [2]int{1000, 1001}
	m.Files["/h/d/g"] = []byte("two")
	m.Files["/h/big"] = make([]byte, effect.HomeFileMax+1)
	m.Files["/out"] = []byte("secret")
	m.Dirs["/h/dir"] = 0o755
	m.Links["/h/l"] = "/out"
	m.Files["/h/l"] = []byte("secret")
	m.Links["/h/d"] = "/elsewhere"
	got, a, err := m.ReadHomeFile("/h", "/h/f")
	if err != nil || string(got) != "one" || a.UID != 1000 || a.GID != 1001 {
		t.Errorf("a file: %q, %+v, %v; want one with its owner", got, a, err)
	}
	for path, want := range map[string]error{
		"/h/l":    syscall.ELOOP,
		"/h/d/g":  syscall.ELOOP,
		"/h/dir":  effect.ErrNotRegular,
		"/h/big":  effect.ErrTooLarge,
		"/h/none": fs.ErrNotExist,
	} {
		if got, _, err := m.ReadHomeFile("/h", path); !errors.Is(err, want) {
			t.Errorf("ReadHomeFile(%s) = %q, %v; want %v", path, got, err, want)
		}
	}
	for _, path := range []string{"/out", "/h", "/h/../out"} {
		if _, _, err := m.ReadHomeFile("/h", path); err == nil {
			t.Errorf("ReadHomeFile(%s): no error, want one for a path not below the home", path)
		}
	}
}

func TestHandRecordsTheNamesOfEachCommand(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["ws x"], m.Results["sh y"] = effecttest.Result{}, effecttest.Result{}
	ctx := context.Background()
	h := m.Hand([]string{"A", "B"})
	if _, err := h.Run(ctx, "ws", "x"); err != nil {
		t.Fatal(err)
	}
	if err := h.Pass(ctx, true, "ws", "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Run(ctx, "sh", "y"); err != nil {
		t.Fatal(err)
	}
	if got := m.Handed["ws x"]; !slices.Equal(got, []string{"A", "B"}) || m.Handed["sh y"] != nil {
		t.Errorf("Handed = %q, want A and B for ws x alone", m.Handed)
	}
	if want := []string{"run ws x", "root ws x", "run sh y"}; !slices.Equal(m.Calls, want) {
		t.Errorf("Calls = %q, want %q", m.Calls, want)
	}
}

func TestMachineRunRootInputRecordsRootsLineAndTheInput(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["ikeward install"] = effecttest.Result{}
	if _, err := m.RunRootInput(context.Background(), []byte("pw"), "ikeward", "install"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Calls, []string{"root ikeward install"}) || !slices.Equal(m.Inputs, []string{"pw"}) {
		t.Errorf("Calls = %q, Inputs = %q; want root's line and the input", m.Calls, m.Inputs)
	}
}

// A line that Results lacks takes the result of the longest start it begins with, and Results wins.
func TestMachineAnswersByALinesStart(t *testing.T) {
	t.Parallel()
	short, long := errors.New("short"), errors.New("long")
	m := effecttest.NewMachine()
	m.Starts["sh -c x "], m.Starts["sh -c x a "] = effecttest.Result{Err: short}, effecttest.Result{Err: long}
	m.Results["sh -c x a 1"] = effecttest.Result{}
	for args, want := range map[string]error{"b 2": short, "a 2": long, "a 1": nil} {
		a := append([]string{"-c", "x"}, strings.Fields(args)...)
		if _, err := m.Run(context.Background(), "sh", a...); !errors.Is(err, want) {
			t.Errorf("sh -c x %s: err = %v, want %v", args, err, want)
		}
	}
	if _, err := m.Run(context.Background(), "sh", "-c", "y"); err == nil {
		t.Error("a line of no start passed")
	}
}

// A link's own mode, as Root may hold it, is never its target's.
func TestMachineStatTakesAModeFromRoot(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/etc/f"], m.Root["/etc/f"] = nil, effect.Attrs{UID: 1, GID: 2, Mode: 0o600}
	m.Links["/etc/l"], m.Root["/etc/l"] = "/etc/f", effect.Attrs{Mode: 0o777}
	for path, link := range map[string]string{"/etc/f": "", "/etc/l": "/etc/f"} {
		got, err := m.Stat(path)
		if want := (effect.Info{Link: link, Mode: 0o600, UID: 1, GID: 2}); err != nil || got != want {
			t.Errorf("Stat(%s) = %+v, %v; want %+v", path, got, err, want)
		}
	}
}

func TestMachineReadsARootFileThatItsModeOpens(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	for path, perm := range map[string]fs.FileMode{"/etc/open": 0o644, "/etc/shut": 0o600} {
		if err := m.WriteRootFile(path, []byte("text"), perm); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := m.ReadFile("/etc/open"); string(got) != "text" || err != nil {
		t.Errorf("a file of mode 644 reads %q, %v; want its text", got, err)
	}
	if _, err := m.ReadFile("/etc/shut"); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("a file of mode 600 reads with %v, want fs.ErrPermission", err)
	}
}
