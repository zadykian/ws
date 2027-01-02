package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// ssh's exit 255 may mean no card plugged in, a host not up yet or a root that lacks the card's key.
// The error names the way on from each, and does so for an ssh that never ran too.
func TestEnrollReadsTheFirstBoot(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	byConsole := "plug a card in, enroll again once it answers, else read /var/log/cloud-init-output.log, " +
		"and root's authorized_keys for the card's key, at its console"
	for _, c := range []struct {
		name string
		err  error
		want string
	}{
		{"a boot that left no ws", effecttest.ExitError(127), "the first boot of lab left no ws there: read " +
			"/var/log/cloud-init-output.log, mend what it names, run sh /var/lib/cloud/instance/scripts/runcmd, " +
			"which takes the boot's steps again, and enroll again"},
		{"no login", effecttest.ExitError(255), "cannot log in to lab: exit status 255: " + byConsole},
		{"no ssh", errors.New("ssh: not found"), "cannot log in to lab: ssh: not found: " + byConsole},
	} {
		p, mac, _, _ := enrollFixture(t)
		mac.Results[bootLine] = effecttest.Result{Err: c.err}
		status, _, stderr := enrollWs(p, "")
		if status != 1 || !strings.Contains(stderr, c.want) || callAt(mac.Calls, hostnameLine) >= 0 {
			t.Errorf("%s: status = %d, stderr = %q, calls %q; want %q and nothing after", c.name, status, stderr, mac.Calls, c.want)
		}
	}
}

// onHost runs enroll's line by the shell, as a host whose programs are the scripts, and returns its
// exit, its output and the calls that the scripts logged.
func onHost(t *testing.T, line string, scripts map[string]string) (code int, out, calls string) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	for name, text := range scripts {
		text = "#!/bin/sh\necho \"${0##*/} $*\" >>'" + log + "'\n" + text + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o700); err != nil { //nolint:gosec // the test's own programs
			t.Fatal(err)
		}
	}
	line = strings.ReplaceAll(line, "[ -x /usr/local/bin/ws ]", "[ -x '"+dir+"/ws' ]")
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", line) //nolint:gosec // enroll's own command, on the test's programs
	cmd.Env = []string{"PATH=" + dir + ":/usr/bin:/bin"}
	text, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	logged, err := os.ReadFile(log) //nolint:gosec // the test's own file
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), string(text), string(logged)
}

// cloud-init exits 1 or 2 after a failed or a degraded boot, which stops nothing. No ws does.
func TestTheWaitAsksForWsAlone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		scripts map[string]string
		want    int
	}{
		{"a boot that passed", map[string]string{"cloud-init": "echo 'status: done'", "ws": ""}, 0},
		{"a boot that failed", map[string]string{"cloud-init": "echo 'status: error'; exit 1", "ws": ""}, 0},
		{"a boot that failed to fetch ws", map[string]string{"cloud-init": "exit 1"}, 127},
		{"a degraded boot with no ws", map[string]string{"cloud-init": "exit 2"}, 127},
	} {
		code, out, calls := onHost(t, firstBootLine, c.scripts)
		if code != c.want || out != "" || calls != "cloud-init status --wait\n" {
			t.Errorf("%s: exit %d, output %q, calls %q; want %d, none and the wait", c.name, code, out, calls, c.want)
		}
	}
}

// The first setup gets a unit where the host has none of the name, and a host that has one joins it or
// runs it again. The exit is the run's. The run under the secrets makes no unit. An upgrade may re-exec
// systemd, which then refuses a question and cuts off a start that waits: neither ends the follow.
func TestARunIsItsUnits(t *testing.T) {
	t.Parallel()
	const made = "systemd-run -q --no-block --unit=ws-first-setup.service -p Type=oneshot -p RemainAfterExit=yes " +
		"-p After=apt-daily-upgrade.service -E HOME=/root -E NEEDRESTART_SUSPEND=1 /usr/local/bin/ws ubuntu host setup --cut-work\n"
	// The first question finds systemd amid its re-exec, the second the job, and the third none.
	const jobs = `echo >>"$0.asked"; case $(wc -l <"$0.asked") in 1) echo refused >&2; exit 1 ;; 2) echo 7 ;; *) echo ;; esac`
	for _, c := range []struct {
		name, fragment string
		run            hostRun
		start          int
		result         string
		exit           int
		made           bool
	}{
		{"a first setup that passes", "", firstRun, 0, "success", 0, true},
		{"a first setup that fails", "", firstRun, 0, "exit-code", 1, true},
		{"a second first setup", "/run/systemd/transient/ws-first-setup.service", firstRun, 0, "success", 0, false},
		{"a run under the secrets", "", fetchRun, 0, "exit-code", 1, false},
		{"a start that systemd refuses", "", fetchRun, 5, "success", 5, false},
	} {
		code, out, calls := onHost(t, c.run.line(), map[string]string{
			"systemctl": "case \"$1 $2 $3\" in\n'show -P FragmentPath') echo '" + c.fragment + "' ;;\n" +
				"'show -P Result') echo " + c.result + " ;;\n'start --no-block '*) exit " + strconv.Itoa(c.start) + " ;;\n" +
				"'show -P Job') " + jobs + " ;;\n*) echo 'Connection reset by peer'; exit 1 ;;\nesac",
			"journalctl": "echo a line\n: >\"${0%/*}/shown\"\nexec /bin/sleep 60", "systemd-run": "",
			"sleep": "until [ -e \"${0%/*}/shown\" ]; do /bin/sleep 0.05; done",
		})
		if code != c.exit || out != "a line\n" || strings.Contains(calls, made) != c.made ||
			!strings.Contains(calls, "systemctl start --no-block "+c.run.unit+"\n") ||
			strings.Count(calls, "systemctl show -P Job ") != 3 || !strings.Contains(calls, "journalctl -f -o cat -u "+c.run.unit+" --since @") {
			t.Errorf("%s: exit %d, output %q, calls %q", c.name, code, out, calls)
		}
	}
}

// A first setup that fails or whose ssh drops ends enroll before it reads a deploy key. The error names
// the unit and the way on.
func TestEnrollEndsWithTheFirstSetup(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for _, c := range []struct {
		name, line, want string
		code             effecttest.ExitError
	}{
		{"a failed setup", firstFollow, "the first setup on lab failed: exit status 1: read journalctl -u ws-first-setup.service " +
			"there, mend what it names and enroll again, which then sends the fleet key", 1},
		{"a lost ssh", firstFollow, "ssh lost lab, where the first setup may go on: journalctl -fu ws-first-setup.service there " +
			"follows it, and another enroll joins it, then sends the fleet key", 255},
		{"a host that ssh cannot ask for its secrets", cloneLine, "cannot tell by ssh whether lab holds /var/lib/ws/secrets: " +
			"exit status 255: enroll again once the host answers", 255},
	} {
		p, mac, _, _ := enrollFixture(t)
		mac.Results[c.line] = effecttest.Result{Err: c.code}
		status, _, stderr := enrollWs(p, "")
		if status != 1 || !strings.Contains(stderr, c.want) || callAt(mac.Calls, deployLine) >= 0 {
			t.Errorf("%s: status = %d, stderr = %q, calls %q; want %q and no read of the deploy key", c.name, status, stderr, mac.Calls, c.want)
		}
	}
}

// cancelAt cancels the run's context where line runs, as a Ctrl-C does, and gives ssh's exit 255.
type cancelAt struct {
	effect.Machine
	line   string
	cancel context.CancelFunc
}

func (m cancelAt) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if strings.Join(append([]string{name}, args...), " ") == m.line {
		m.cancel()
		return nil, effecttest.ExitError(255)
	}
	return m.Machine.Run(ctx, name, args...)
}

func (m cancelAt) PassInput(ctx context.Context, input []byte, name string, args ...string) error {
	if strings.Join(append([]string{name}, args...), " ") == m.line {
		m.cancel()
		return effecttest.ExitError(255)
	}
	return m.Machine.PassInput(ctx, input, name, args...)
}

// A Ctrl-C ends enroll alone: the boot or the run goes on on the host, and no ssh failed.
func TestEnrollStopsWaitingOnACtrlC(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for line, want := range map[string]string{
		bootLine: "enroll stopped waiting for the first boot of lab, which goes on there: enroll again once it ends",
		firstFollow: "the first setup still runs on lab: journalctl -fu ws-first-setup.service there follows it, and another " +
			"enroll joins it, then sends the fleet key",
		followRun: "the setup under the secrets still runs on lab: journalctl -fu ws-secrets-fetch.service there follows it, " +
			"and another enroll joins it, then adds the guests' signing keys",
	} {
		p, mac, _, _ := enrollFixture(t)
		ctx, cancel := context.WithCancel(t.Context())
		p.Machine = cancelAt{Machine: mac, line: line, cancel: cancel}
		var stderr strings.Builder
		status := enginecli.Execute(ctx, enginecli.Root(p, Command(p)), []string{"macos", "servers", "enroll", "lab"},
			strings.NewReader(""), io.Discard, &stderr)
		cancel()
		if status == 0 || !strings.Contains(stderr.String(), want) || callAt(mac.Calls, guestsLine) >= 0 {
			t.Errorf("status = %d, stderr = %q; want %q", status, stderr.String(), want)
		}
	}
}
