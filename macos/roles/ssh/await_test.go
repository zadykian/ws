package ssh

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/effect/local"
)

// sockets makes a home with the directory of ssh's sockets, and returns both.
func sockets(t *testing.T) (home, dir string) {
	t.Helper()
	home = t.TempDir()
	dir = filepath.Join(home, ".ssh/ws")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return home, dir
}

// startSSH runs a process that ps shows as ssh -c read host.srv, and which lives until its test ends
// it. It returns its pid and the func that ends it.
func startSSH(t *testing.T) (pid string, end func()) {
	t.Helper()
	in, out, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh")
	cmd.Args, cmd.Stdin = []string{"ssh", "-c", "read line", "host.srv"}, in
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	end = func() { _ = out.Close(); _ = cmd.Wait(); _ = in.Close() }
	t.Cleanup(end)
	return strconv.Itoa(cmd.Process.Pid), end
}

func named(t *testing.T, dir string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(dir, "a1.login")) //nolint:gosec // the test's own file
	if err != nil {
		t.Fatal(err)
	}
	pid, _, _ := strings.Cut(string(text), " ")
	return pid
}

// Real processes and the real ps: the second waits while the first runs, and goes on as it ends.
func TestAwaitHoldsTheSecond(t *testing.T) {
	t.Parallel()
	home, dir := sockets(t)
	first, endFirst := startSSH(t)
	second, _ := startSSH(t)
	Await(t.Context(), local.OSMachine{}, home, "a1", first)
	if got := named(t, dir); got != first {
		t.Fatalf("the marker names %q, want the first ssh, %s", got, first)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		Await(t.Context(), local.OSMachine{}, home, "a1", second)
	}()
	select {
	case <-done:
		t.Fatal("the second went on while the first logs in")
	case <-time.After(3 * loginTick):
	}
	endFirst()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("the second still waits, 20 s after the first ended")
	}
	if got := named(t, dir); got != second {
		t.Errorf("the marker names %q, want the second ssh, %s", got, second)
	}
}

// A live connection ends the wait, and one that is there already costs no program.
func TestAwaitRidesASocket(t *testing.T) {
	t.Parallel()
	home, dir := sockets(t)
	first, _ := startSSH(t)
	second, _ := startSSH(t)
	Await(t.Context(), local.OSMachine{}, home, "a1", first)
	done := make(chan struct{})
	go func() {
		defer close(done)
		Await(t.Context(), local.OSMachine{}, home, "a1", second)
	}()
	l, err := net.Listen("unix", filepath.Join(dir, "a1"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("the second still waits, 20 s after the socket")
	}
	if got := named(t, dir); got != first {
		t.Errorf("the marker names %q, want the first ssh, %s", got, first)
	}
	m := effecttest.NewMachine()
	Await(t.Context(), m, home, "a1", second)
	if len(m.Calls) != 0 {
		t.Errorf("a session with a live connection ran %q, want nothing", m.Calls)
	}
}

const ps = "ps -ww -o pid= -o ppid= -o etime= -o args= -p "

// sshs is a machine whose ps shows each pid with its arguments, as the child of a shell, 1.
func sshs(args map[string]string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results[ps+"1"] = effecttest.Result{Out: []byte("    1     0 02-03:04:05 -zsh\n")}
	line := func(pid string) string { return "   " + pid + "     1       00:00 " + args[pid] + "\n" }
	for pid := range args {
		m.Results[ps+pid] = effecttest.Result{Out: []byte(line(pid))}
		for other := range args {
			m.Results[ps+pid+","+other] = effecttest.Result{Out: []byte(line(pid) + line(other))}
		}
	}
	return m
}

// waits is how long Await holds pid on m, by the clock of synctest's bubble.
func waits(t *testing.T, m *effecttest.Machine, home, hash, pid string) time.Duration {
	t.Helper()
	start := time.Now()
	Await(t.Context(), m, home, hash, pid)
	return time.Since(start)
}

func TestAwaitEndsAfterItsBound(t *testing.T) {
	t.Parallel()
	home, dir := sockets(t)
	synctest.Test(t, func(t *testing.T) {
		m := sshs(map[string]string{"11": "ssh host.srv", "12": "/usr/bin/ssh host.srv", "13": "ssh host.srv", "14": "ssh srv"})
		if took := waits(t, m, home, "a1", "11"); took != 0 {
			t.Errorf("the first waited %s, want nothing", took)
		}
		if took := waits(t, m, home, "b2", "14"); took != 0 {
			t.Errorf("a login to another machine waited %s, want nothing", took)
		}
		time.Sleep(20 * time.Second)
		// The first's marker is 60 s old before the second has waited as long.
		if took := waits(t, m, home, "a1", "12"); took != 40*time.Second {
			t.Errorf("the second waited %s, want 40s", took)
		}
		if got := named(t, dir); got != "12" {
			t.Errorf("the marker names %q, want 12", got)
		}
		if took := waits(t, m, home, "a1", "12"); took != 0 {
			t.Errorf("an ssh that reads its config again waited %s for itself", took)
		}
	})
}

// A guest's ssh and its jump's, which ssh starts as its child, have one bound together.
func TestAwaitCountsTheGuestsWait(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, parent string
		want         time.Duration
	}{
		{"a guest's that waited", "10 1 00:45 ssh srv", 15 * time.Second},
		{"a guest's that did not", "10 1 00:00 ssh srv", loginBound},
		{"a guest's that waited to the end", "10 1 01:00 ssh srv", 0},
		{"one of days", "10 1 02-03:04:05 ssh srv", 0},
		{"a shell", "10 1 00:45 -zsh", loginBound},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			home, dir := sockets(t)
			synctest.Test(t, func(t *testing.T) {
				m := sshs(map[string]string{"11": "ssh host.srv"})
				jump := "12 10 00:00 ssh -W [main.srv]:22 host.srv\n"
				m.Results[ps+"10"] = effecttest.Result{Out: []byte(c.parent + "\n")}
				m.Results[ps+"12"] = effecttest.Result{Out: []byte(jump)}
				m.Results[ps+"12,11"] = effecttest.Result{Out: append([]byte(jump), m.Results[ps+"11"].Out...)}
				if took := waits(t, m, home, "a1", "11"); took != 0 {
					t.Errorf("the first waited %s, want nothing", took)
				}
				if took := waits(t, m, home, "a1", "12"); took != c.want {
					t.Errorf("the jump waited %s, want %s", took, c.want)
				}
				if want := map[bool]string{true: "12", false: "11"}[c.want == loginBound]; named(t, dir) != want {
					t.Errorf("the marker names %q, want %s", named(t, dir), want)
				}
			})
		})
	}
}

// A marker that holds nobody, whatever its text, and an ssh that makes no connection to share.
func TestAwaitGoesOnAtOnce(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, marker, args, after string
	}{
		{"its ssh ended", "99 NOW\n", "ssh srv", "12"},
		{"its pid is another program's", "50 NOW\n", "ssh srv", "12"},
		{"its ssh ended, on macOS", "51 NOW\n", "ssh srv", "12"},
		{"its ssh ended, on Linux", "52 NOW\n", "ssh srv", "12"},
		{"old", "11 OLD\n", "ssh srv", "12"},
		{"of a time ahead", "11 AHEAD\n", "ssh srv", "12"},
		{"cut short", "11 NOW", "ssh srv", "12"},
		{"empty", "", "ssh srv", "12"},
		{"of no meaning", "x y z\n", "ssh srv", "12"},
		{"for ssh -G", "11 NOW\n", "ssh -G srv", "11"},
		{"for a socket of its own", "11 NOW\n", "ssh -o ControlPath=none srv", "11"},
		{"for no ssh", "11 NOW\n", "zsh srv", "11"},
		{"for scp with nobody ahead", "99 NOW\n", "ssh -oControlMaster=no -- srv sftp", "99"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			home, dir := sockets(t)
			synctest.Test(t, func(t *testing.T) {
				at := func(d time.Duration) string { return strconv.FormatInt(time.Now().Add(d).UnixMilli(), 10) }
				text := strings.NewReplacer("NOW", at(0), "OLD", at(-loginBound), "AHEAD", at(time.Minute)).Replace(c.marker)
				if err := os.WriteFile(filepath.Join(dir, "a1.login"), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
				m := sshs(map[string]string{"11": "ssh host.srv", "12": c.args, "50": "vim", "51": "<defunct>", "52": "[ssh] <defunct>"})
				m.Results[ps+"12,99"] = m.Results[ps+"12"]
				if took := waits(t, m, home, "a1", "12"); took != 0 {
					t.Errorf("it waited %s, want nothing", took)
				}
				if got := named(t, dir); got != c.after {
					t.Errorf("the marker names %q, want %s", got, c.after)
				}
			})
		})
	}
}

// A process that holds the marker's lock and never ends, as a stopped one, holds nobody past the bound.
func TestAwaitPassesALock(t *testing.T) {
	t.Parallel()
	home, dir := sockets(t)
	marker, err := os.Create(filepath.Join(dir, "a1.login")) //nolint:gosec // the test's own file
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = marker.Close() }()
	if err := syscall.Flock(int(marker.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		if took := waits(t, sshs(map[string]string{"12": "ssh srv"}), home, "a1", "12"); took != loginBound {
			t.Errorf("it waited %s, want %s", took, loginBound)
		}
	})
}
