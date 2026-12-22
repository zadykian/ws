package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// notifyAPI is the fake Bot API's address, WS_NOTIFY_API's on the runner.
	notifyAPI = "127.0.0.1:18080"
	// notifyUnit is the cases' unit that fails, and notifyInstance the notifier's for it.
	notifyUnit     = "ci-notify-fail.service"
	notifyInstance = "ws-notify@" + notifyUnit + ".service"
	// notifyLocal is the cases' mise file of the doctor's checks.
	notifyLocal = "/opt/ws/ubuntu/host/mise.local.toml"
	// notifyDown holds the cases' check of the doctor's down while it stands.
	notifyDown = "/run/ci-notify-down"
	// notifyEnv is the host's file of the bot's token.
	notifyEnv = "/etc/ws/notify.env"
)

// notify holds the cases of the Telegram notifier, which the first secrets run set up. The doctor's
// timer would send verdicts of its own amid the cases', so it stops till their end, and a run under
// way ends first. The cases' mise file skips the check units, which wants it.
func (w *secretsWork) notify(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(notifyLocal); !errors.Is(err, os.ErrNotExist) {
		e2e.Fatal(t, fmt.Errorf("%s stands before the cases", notifyLocal))
	}
	var b *notifyBot
	ended := false
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), 5*e2e.Bound)
		defer cancel()
		if err := notifyEnd(ctx, b); ended {
			e2e.Fatal(t, err)
		} else if err != nil {
			t.Error(err)
		}
	}()
	ctx := t.Context()
	e2e.Fatal(t, e2e.Run(ctx, "systemctl", "stop", "ws-doctor.timer", "ws-doctor.service").Exits(0))
	b = notifyStart()
	e2e.Must(t, "the fake Bot API listens", func(ctx context.Context) error {
		if b.listen != nil {
			return b.listen
		}
		return e2e.Poll(ctx, 10*time.Second, e2e.Step, ran("curl", "-s", "-o", "/dev/null", "http://"+notifyAPI+"/"))
	})
	e2e.Check(t, "notify.env is root's 600", printing("600 root root", "stat", "-c", "%a %U %G", notifyEnv))
	e2e.Check(t, "notify.env holds the token", func(context.Context) error {
		data, err := os.ReadFile(notifyEnv)
		if err != nil {
			return err
		}
		if !slices.Contains(strings.Split(string(data), "\n"), "WS_TELEGRAM_TOKEN="+w.bot) {
			return errors.New("no line of notify.env sets the token seeded")
		}
		return nil
	})
	e2e.Check(t, "main holds no notify.env", ran(inMain("test", "!", "-e", notifyEnv)...))
	e2e.Must(t, "notify test sends one message", ran(ws, "ubuntu", "host", "notify", "test"))
	e2e.Check(t, "the test arrives", b.took(1, w.host+": a test of ws's notifier"))
	e2e.Check(t, "the test went to the token's path and the chat", b.addressed(w.bot, w.chat))

	e2e.Check(t, "ssh.service fails to the notifier", printing("ws-notify@ssh.service.service",
		"systemctl", "show", "-P", "OnFailure", "ssh.service"))
	e2e.Check(t, "the doctor's unit hides the drop-in", printing("", "systemctl", "show", "-P", "OnFailure", "ws-doctor.service"))
	e2e.Check(t, "the notifier's unit hides the drop-in", printing("", "systemctl", "show", "-P", "OnFailure",
		"ws-notify@x.service.service"))
	w.failures(t, b)
	w.transient(t, b)
	w.verdicts(t, b)
	w.stoppedUnit(t, b)
	// The journal is read whole first, so that a failed read fails the case.
	e2e.Check(t, "the journal since the cases' start holds no token", func(ctx context.Context) error {
		r := e2e.Run(ctx, "journalctl", "--no-pager", "-q", "--since", fmt.Sprintf("@%d", w.start.Unix()))
		if err := secretsHidden(r); err != nil {
			return err
		}
		return secretsNone("the journal", r.Stdout, []string{w.bot})
	})
	ended = true
}

// failures holds the cases of a unit that fails, which sends one message with systemd's result.
// Its own start limit stays out of the count, and each start waits for the last instance to end,
// as a start of one that runs merges.
func (w *secretsWork) failures(t *testing.T, b *notifyBot) {
	t.Helper()
	ctx := t.Context()
	unit := "[Unit]\nStartLimitIntervalSec=0\n[Service]\nType=oneshot\nExecStart=/bin/false\n"
	e2e.Fatal(t, os.WriteFile("/run/systemd/system/"+notifyUnit, []byte(unit), 0o644)) //nolint:gosec // systemd reads it, as each unit
	e2e.Fatal(t, e2e.Run(ctx, "systemctl", "daemon-reload").Exits(0))
	settled := func(ctx context.Context) error {
		if err := empty("systemctl", "list-jobs", "--no-legend", notifyInstance)(ctx); err != nil {
			return err
		}
		state, err := text(ctx, "systemctl", "show", "-P", "ActiveState", notifyInstance)
		if err != nil {
			return err
		}
		if state != "inactive" && state != "failed" {
			return fmt.Errorf("%s is %s", notifyInstance, state)
		}
		return nil
	}
	failsOnce := func(ctx context.Context) error {
		if err := e2e.Run(ctx, "systemctl", "start", notifyUnit).Refused(); err != nil {
			return err
		}
		return e2e.Poll(ctx, 30*time.Second, e2e.Step, settled)
	}
	failure := w.host + ": " + notifyUnit + " failed (exit-code)"
	e2e.Must(t, "a failed unit starts the notifier", failsOnce)
	e2e.Check(t, "it sends one message", func(ctx context.Context) error {
		return e2e.Poll(ctx, 30*time.Second, e2e.Step, b.took(1, failure))
	})
	e2e.Check(t, "the failure went to the token's path and the chat", b.addressed(w.bot, w.chat))
	for range 4 {
		e2e.Must(t, "the unit fails again", failsOnce)
	}
	e2e.Check(t, "a unit in a loop sends 3 messages an hour", b.took(3, failure))
	e2e.Check(t, "the notifier stops at its start limit", printing("start-limit-hit",
		"systemctl", "show", "-P", "Result", notifyInstance))
}

// verdicts holds the cases of the doctor's verdict, by a check of the cases' own that fails while
// notifyDown stands. The runner's reboot check skips, as in the doctor's cases, and so does units,
// as the timer stands stopped. The units that the cases failed are reset first.
func (w *secretsWork) verdicts(t *testing.T, b *notifyBot) {
	t.Helper()
	ctx := t.Context()
	e2e.Fatal(t, e2e.Run(ctx, "systemctl", "reset-failed", notifyUnit, "ws-notify@*").Exits(0))
	var local bytes.Buffer
	local.WriteString("[doctor.checks.ci-notify]\ndescription = \"the cases hold the check up\"\n" +
		"run = \"test ! -e " + notifyDown + "\"\nhint = \"ci\"\ntimeout = \"5s\"\n" +
		"[doctor.checks.units]\ndescription = \"skipped while the timer stands stopped\"\nrun = \"true\"\n" +
		"timeout = \"5s\"\nos = [\"macos\"]\n")
	if _, err := os.Stat("/run/reboot-required"); err == nil {
		local.WriteString("[doctor.checks.reboot]\ndescription = \"skipped on the runner\"\nrun = \"true\"\n" +
			"timeout = \"5s\"\nos = [\"macos\"]\n")
	}
	e2e.Fatal(t, os.WriteFile(notifyLocal, local.Bytes(), 0o644)) //nolint:gosec // mise reads it, as the tree's own files
	e2e.Fatal(t, os.Chmod(notifyLocal, 0o644))                    //nolint:gosec // as install -m 0644 sets it
	// doctor is a case whose doctor runs and says the verdict, on its standard error.
	doctor := func(verdict string) func(context.Context) error {
		return func(ctx context.Context) error {
			r := e2e.Run(ctx, ws, "ubuntu", "host", "notify", "doctor")
			if err := r.Exits(0); err != nil {
				return err
			}
			if !slices.Contains(strings.Split(r.Stderr, "\n"), verdict) {
				return fmt.Errorf("no line of the doctor's is %q:\n%s", verdict, r.Stderr)
			}
			return nil
		}
	}
	sentOnce := func(context.Context) error {
		got := b.count(func(t string) bool { return strings.HasPrefix(t, w.host+": the doctor ") })
		return e2e.Equal(got, 1)
	}
	e2e.Must(t, "the doctor passes", doctor("the doctor passes"))
	e2e.Fatal(t, os.WriteFile(notifyDown, nil, 0o600))
	e2e.Must(t, "the doctor fails on the cases' check", doctor("the doctor fails: ci-notify"))
	e2e.Check(t, "a fail sends one message, naming the check", b.took(1, w.host+": the doctor fails:\n- ci-notify: ci"))
	e2e.Must(t, "the same fail stands", doctor("the doctor fails: ci-notify"))
	e2e.Check(t, "the same fail sends nothing more", sentOnce)
	e2e.Fatal(t, os.Remove(notifyDown))
	e2e.Must(t, "the doctor passes again", doctor("the doctor passes"))
	e2e.Check(t, "the pass sends one message", b.took(1, w.host+": the doctor passes again"))
}

// notifyEnd stops the fake, removes the cases' files, resets their units and starts the doctor's
// timer again.
func notifyEnd(ctx context.Context, b *notifyBot) error {
	if b != nil {
		_ = b.server.Close()
	}
	var errs []error
	for _, file := range []string{"/run/systemd/system/" + notifyUnit, notifyLocal, notifyDown, "/var/lib/ws/notify/verdict"} {
		if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	errs = append(errs, e2e.Run(ctx, "systemctl", "daemon-reload").Exits(0))
	_ = e2e.Run(ctx, "systemctl", "reset-failed", notifyUnit, "ws-notify@*").Exits(0)
	errs = append(errs, e2e.Run(ctx, "systemctl", "start", "ws-doctor.timer").Exits(0))
	return errors.Join(errs...)
}
