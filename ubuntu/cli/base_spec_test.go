package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
)

// The swap and vm.swappiness are the kernel's, which a container shares with its host, so base's
// units that set them are tried on the fake machine alone.

const swappinessFile = "/etc/sysctl.d/99-swappiness.conf"

// baseUnits loads the specs of side for its default values on m and u, and returns their units in
// the order they run, with what they say on out.
func baseUnits(t *testing.T, side string, m *effecttest.Machine, u *effecttest.Units) ([]kind.Unit, *effecttest.Out) {
	out := &effecttest.Out{}
	return loadSpecs(t, kind.Env{M: m, U: u, Out: out, Data: sideValues(t)[side], Side: side, Self: selfPath}), out
}

func TestBaseSwapOffInAContainer(t *testing.T) {
	t.Parallel()
	for _, mark := range []string{"/.dockerenv", "/run/.containerenv", "/run/systemd/container"} {
		m := effecttest.NewMachine()
		m.Files[mark] = nil
		units, out := baseUnits(t, "host", m, &effecttest.Units{})
		for _, name := range []string{"service/base-swap", "state/base-swap", "service/base-sysctl"} {
			if got := applyUnit(t, units, name); got != nil {
				t.Errorf("%s, %s: plan %q, want none", mark, name, got)
			}
			if !slices.Contains(out.Lines, "say: "+name+`: off on this machine, as its container is "yes"`) {
				t.Errorf("%s, %s: said %q, want the unit off", mark, name, out.Lines)
			}
		}
		if slices.ContainsFunc(m.Calls, func(c string) bool {
			return strings.Contains(c, "/proc/swaps") || strings.Contains(c, "/proc/sys/vm") || strings.HasPrefix(c, "root ")
		}) {
			t.Errorf("%s: calls %q, want no read of the swap or the kernel's settings", mark, m.Calls)
		}
	}
}

const (
	swapsHead  = "Filename\tType\tSize\tUsed\tPriority\n"
	zramArea   = "/dev/zram0 partition\t8388604\t0\t100\n"
	plainLines = "# /swap.img none swap sw 0 0\nUUID=a / ext4 defaults 0 1\n/srv/swap /swap ext4 noswap 0 2\n"
)

func TestBaseSwapLeavesZramAlone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		areas, lines string
		file, due    bool
	}{
		"the installer's file":        {"AREA file\t4194300\t12\t-2\n", "/swap.img\tnone\tswap\tsw\t0\t0\n", true, true},
		"a provider's partition":      {"AREA partition\t4194300\t0\t-2\n", "UUID=b  none swap sw,pri=1 0 0\n", false, true},
		"two areas with no line":      {"AREA file\t4\t0\t-2\nAREA2 file\t4\t0\t-3\n", "", false, true},
		"a file with a space":         {"AREA\\040b file\t4\t0\t-2\n", "/area\\040b none swap sw 0 0\n", false, true},
		"a line whose area is off":    {"", "  UUID=b none swap sw 0 0\nLABEL=c none swap defaults\n", false, true},
		"a label with a hash sign":    {"", "LABEL=swap#1 none swap sw 0 0\n", false, true},
		"the installer's file unused": {"", "", true, true},
		"zram alone":                  {"", "", false, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSwapTrial(t, c.areas, c.lines, c.file, "")
			if got := s.due(t); got != c.due {
				t.Fatalf("due = %t at first, want %t", got, c.due)
			}
			if err := s.run(t); err != nil {
				t.Fatalf("the run: %v", err)
			}
			s.holds(t, zramArea, "", "daemon-reload\n", false)
			if s.due(t) {
				t.Error("still due after its run")
			}
		})
	}
}

// The kernel refuses a swapoff that memory cannot take, and the swap is then still in use.
func TestBaseSwapStaysDueAfterAFailure(t *testing.T) {
	t.Parallel()
	const area, line = "/swap.img file\t4194300\t12\t-2\n", "/swap.img none swap sw 0 0\n"
	for broken, want := range map[string]struct{ areas, lines string }{
		"swapoff":   {area + zramArea, line},
		"systemctl": {zramArea, ""},
	} {
		t.Run(broken, func(t *testing.T) {
			t.Parallel()
			s := newSwapTrial(t, area, line, true, broken)
			if err := s.run(t); err == nil {
				t.Errorf("the run passed, want %s to fail it", broken)
			}
			s.holds(t, want.areas, want.lines, "", true)
			if !s.due(t) {
				t.Error("not due after a run that failed")
			}
		})
	}
}

// swapTrial is the swap's shell text on files of the test's own. Its PATH, bins, holds the tools it
// names alone, with a swapoff and a systemctl of the test's: the real ones act on the machine.
type swapTrial struct{ bins, swaps, fstab, file, calls string }

// newSwapTrial writes the files that the text reads, AREA in areas being a path of the test's. The tool
// that broken names fails and does nothing.
func newSwapTrial(t *testing.T, areas, lines string, file bool, broken string) swapTrial {
	t.Helper()
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	s := swapTrial{bins: t.TempDir(), swaps: at("swaps"), fstab: at("fstab"), file: at("img"), calls: at("calls")}
	given := map[string]string{
		s.swaps: swapsHead + strings.ReplaceAll(areas, "AREA", at("area")) + zramArea,
		s.fstab: plainLines + lines,
		s.calls: "",
	}
	if file {
		given[s.file] = "old pages"
	}
	for p, text := range given {
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tool := range []string{"awk", "grep", "rm", "sed", "xargs"} {
		program, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(program, filepath.Join(s.bins, tool)); err != nil {
			t.Fatal(err)
		}
	}
	// As the kernel does, swapoff takes an area out of the list, where a space is \040.
	tools := map[string]string{
		"swapoff":   `for area; do area=$(echo "$area" | sed 's/ /\\\\040/g'); sed -i "\\|^$area |d" '` + s.swaps + `'; done`,
		"systemctl": `echo "$@" >>'` + s.calls + `'`,
	}
	if broken != "" {
		tools[broken] = "exit 1"
	}
	for tool, text := range tools {
		if err := os.WriteFile(filepath.Join(s.bins, tool), []byte("#!/bin/sh\n"+text+"\n"), 0o700); err != nil { //nolint:gosec // G306: a program the test runs
			t.Fatal(err)
		}
	}
	return s
}

// run and due give the unit's run and its check, by the script that holds the part named.
func (s swapTrial) run(t *testing.T) error { return s.shell(t, "swapoff") }
func (s swapTrial) due(t *testing.T) bool  { return s.shell(t, "grep -Eq") != nil }

func (s swapTrial) shell(t *testing.T, part string) error {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", script(t, "base", part), "sh", s.swaps, s.fstab, s.file) //nolint:gosec // G204: the role's own script
	cmd.Env = []string{"PATH=" + s.bins}
	return cmd.Run()
}

// holds checks the areas, the swap lines of /etc/fstab, systemctl's calls and whether the file stands.
func (s swapTrial) holds(t *testing.T, areas, lines, calls string, file bool) {
	t.Helper()
	for p, want := range map[string]string{s.swaps: swapsHead + areas, s.fstab: plainLines + lines, s.calls: calls} {
		if got, err := os.ReadFile(p); err != nil || string(got) != want { //nolint:gosec // the test's own file
			t.Errorf("%s holds %q, %v; want %q", filepath.Base(p), got, err, want)
		}
	}
	if _, err := os.Stat(s.file); errors.Is(err, os.ErrNotExist) == file {
		t.Errorf("the installer's file: %v, want it to stand: %t", err, file)
	}
}

func TestBaseSwappinessFileInAContainer(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/.dockerenv"] = nil
	units, _ := baseUnits(t, "guest", m, &effecttest.Units{})
	applyUnit(t, units, "file/base-swappiness")
	got := string(m.Files[swappinessFile])
	if !strings.HasPrefix(got, "# Written by github.com/zadykian/ws") || !strings.HasSuffix(got, "\nvm.swappiness = 10\n") {
		t.Errorf("the file:\n%s\nwant the header and vm.swappiness = 10", got)
	}
}
