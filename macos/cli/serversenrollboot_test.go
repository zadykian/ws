package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The records that cloud-init writes: bootStages is the stages before its last one, which runs ws's
// setup, and each record ends with that one's state.
const (
	bootStages = `{"v1": {"datasource": "DataSourceNone", "stage": null,
"init-local": {"start": 3.1, "finished": 3.9, "errors": [], "recoverable_errors": {}},
"init": {"start": 6.2, "finished": 7.5, "errors": [], "recoverable_errors": {}},
"modules-config": {"start": 9.4, "finished": 9.9, "errors": [], "recoverable_errors": {}},
"modules-final": `
	passedBoot = bootStages + `{"start": 11.4, "finished": 751.8, "errors": [], "recoverable_errors": {}}}}`
	failedBoot = bootStages + `{"start": 11.4, "finished": 751.8, "errors": ["('scripts_user', RuntimeError(...))"], "recoverable_errors": {}}}}`
	warnedBoot = bootStages + `{"start": 11.4, "finished": 751.8, "errors": [], "recoverable_errors": {"WARNING": ["a key"]}}}}`
	setupsBoot = bootStages + `{"start": 11.4, "finished": null, "errors": [], "recoverable_errors": {}}}}`
)

// ssh's exit 255 may mean no card plugged in, a host not up yet or a root that lacks the card's key.
// The error names the way on from each, and does so for an ssh that never ran too.
func TestEnrollReadsTheFirstBoot(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	byConsole := "plug a card in, enroll again once it answers, else read /var/log/cloud-init-output.log, " +
		"and root's authorized_keys for the card's key, at its console"
	mend := ": read /var/log/cloud-init-output.log there, then run ws ubuntu host setup, reboot it and enroll again"
	failed := "the first boot of lab failed" + mend
	for _, c := range []struct {
		name, out string
		err       error
		ok        bool
		want      string
	}{
		{"a boot that passed", "this\n" + passedBoot, nil, true, ""},
		{"a boot that failed", "this\n" + failedBoot, nil, false, failed},
		{"a cloud-init that died in the setup", "this\n" + setupsBoot, nil, false, failed},
		{"a boot with warnings", "this\n" + warnedBoot, nil, true,
			"the first boot of lab ended with warnings: read /var/log/cloud-init-output.log there"},
		{"an installer's host rebooted since", "earlier\n" + passedBoot, nil, true, ""},
		{"an installer's host rebooted after a failed boot", "earlier\n" + failedBoot, nil, true,
			"the first boot of lab failed, or a reboot cut it: where enroll fails too, run ws ubuntu host setup there"},
		{"an installer's host rebooted in its setup", "earlier\n" + setupsBoot, nil, true,
			"the first boot of lab failed, or a reboot cut it"},
		{"an installer's host whose record a power cut left short", "earlier\n" + bootStages, nil, true,
			"the first boot of lab failed, or a reboot cut it"},
		{"a cloud-init that never ran", "earlier\n", nil, true, ""},
		{"no cloud-init", "", effecttest.ExitError(127), true, ""},
		{"no record", "this\n", nil, false,
			"cannot read cloud-init's record of the first boot of lab: unexpected end of JSON input" + mend},
		{"a read that failed", "this\n", effecttest.ExitError(1), false,
			"cannot read how the first boot of lab ended: exit status 1" + mend},
		{"no login", "", effecttest.ExitError(255), false, "cannot log in to lab: exit status 255: " + byConsole},
		{"no ssh", "", errors.New("ssh: not found"), false, "cannot log in to lab: ssh: not found: " + byConsole},
	} {
		p, mac, _, _ := enrollFixture(t, nil)
		mac.Results[bootLine] = effecttest.Result{Out: []byte(c.out), Err: c.err}
		status, _, stderr := enrollWs(p, "")
		if (status == 0) != c.ok || !strings.Contains(stderr, c.want) || (callAt(mac.Calls, sealLine) >= 0) != c.ok {
			t.Errorf("%s: status = %d, stderr = %q; want %q", c.name, status, stderr, c.want)
		}
		said := strings.Contains(stderr, "the first boot of lab ended") || strings.Contains(stderr, "the first boot of lab failed")
		if said && c.want == "" {
			t.Errorf("%s: stderr = %q, want no word of a boot that went wrong", c.name, stderr)
		}
	}
}

// bootHost is a host's files of cloud-init and its programs, below a directory of the test's.
type bootHost struct{ run, data, bin string }

// newBootHost makes a host with cloud-init, whose systemctl runs the script.
func newBootHost(t *testing.T, systemctl string) bootHost {
	t.Helper()
	dir := t.TempDir()
	h := bootHost{run: filepath.Join(dir, "run"), data: filepath.Join(dir, "data"), bin: filepath.Join(dir, "bin")}
	for _, d := range []string{h.run, h.data, h.bin} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// What the installer's host answers amid its setup, as its cloud-init is disabled by then.
	h.write(t, filepath.Join(h.bin, "cloud-init"), "#!/bin/sh\necho 'status: disabled'\n")
	h.write(t, filepath.Join(h.bin, "systemctl"), "#!/bin/sh\ncd '"+dir+"' || exit\n"+systemctl)
	return h
}

func (h bootHost) write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o700); err != nil { //nolint:gosec // the test's own programs
		t.Fatal(err)
	}
}

// links makes the links that cloud-init makes in /run, to the files of the record.
func (h bootHost) links(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := os.Symlink("../data/"+name, filepath.Join(h.run, name)); err != nil {
			t.Fatal(err)
		}
	}
}

// line runs firstBootLine on the host, by the shell, with the host's own programs first.
func (h bootHost) line(t *testing.T) string {
	t.Helper()
	text := strings.NewReplacer("/run/cloud-init", h.run, "/var/lib/cloud/data", h.data).Replace(firstBootLine)
	cmd := exec.CommandContext(t.Context(), "sh", "-c", text) //nolint:gosec // enroll's own command, on the test's files
	cmd.Env = []string{"PATH=" + h.bin + ":/usr/bin:/bin"}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v, after %q", err, out)
	}
	return string(out)
}

// A daemon-reexec in the setup fails one systemctl, and the next says that cloud-init runs. Then the
// setup ends, and the wait gives the record that it leaves.
func TestTheWaitLastsThroughTheSetup(t *testing.T) {
	t.Parallel()
	h := newBootHost(t, `echo "$*" >>calls
case $(wc -l <calls) in
1) echo 'Failed to connect to bus' >&2; exit 1 ;;
2) echo active ;;
*) mv data/ended data/status.json; echo '{}' >data/result.json; ln -s ../data/result.json run/result.json; echo deactivating ;;
esac
`)
	h.write(t, filepath.Join(h.data, "status.json"), setupsBoot)
	h.write(t, filepath.Join(h.data, "ended"), passedBoot)
	h.links(t, "status.json")
	if got, want := h.line(t), "this\n"+passedBoot; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Each of these hosts has no setup to wait for, so the wait ends at once.
func TestTheWaitEndsWithNoSetup(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, systemctl, record string
		links                   []string
		want                    string
	}{
		{"a boot that ended", "echo inactive", passedBoot, []string{"status.json", "result.json"}, "this\n" + passedBoot},
		{"a cloud-init that died", "echo failed", setupsBoot, []string{"status.json"}, "this\n" + setupsBoot},
		{"an installer's host after a reboot", "echo inactive", passedBoot, nil, "earlier\n" + passedBoot},
		{"a cloud-init that never ran", "echo inactive", "", nil, "earlier\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h := newBootHost(t, c.systemctl)
			h.write(t, filepath.Join(h.data, "result.json"), "{}")
			if c.record != "" {
				h.write(t, filepath.Join(h.data, "status.json"), c.record)
			}
			h.links(t, c.links...)
			if got := h.line(t); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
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

// A Ctrl-C ends enroll's wait alone: the first boot goes on, and no ssh failed.
func TestEnrollStopsWaitingForTheFirstBoot(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t, nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p.Machine = cancelAt{Machine: mac, line: bootLine, cancel: cancel}
	var stderr strings.Builder
	status := enginecli.Execute(ctx, enginecli.Root(p, Command(p)), []string{"macos", "servers", "enroll", "--server", "lab"},
		strings.NewReader(""), io.Discard, &stderr)
	want := "enroll stopped waiting for the first boot of lab, which goes on there: enroll again once it ends"
	if status == 0 || !strings.Contains(stderr.String(), want) || callAt(mac.Calls, sealLine) >= 0 {
		t.Errorf("status = %d, stderr = %q; want %q", status, stderr.String(), want)
	}
}
