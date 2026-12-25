package metal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// bootInstaller boots the stick by its menu's own entry, typed into GRUB for a serial console.
// noprompt is there as nobody presses Enter to take the stick out. autoinstall is no step of a
// person's: it changes nothing while ws's answers keep a screen. A word before --- stays off the
// installed host.
func (m *machine) bootInstaller(ctx context.Context) error {
	if err := m.start(ctx, true); err != nil {
		return err
	}
	serial := m.now().serial
	if _, err := serial.expect(ctx, m.left(bootBound), "GNU GRUB"); err != nil {
		return err
	}
	if err := serial.send(ctx, "c"); err != nil {
		return err
	}
	for _, line := range []string{
		"linux /casper/vmlinuz autoinstall noprompt console=ttyS0,115200 ---",
		"initrd /casper/initrd",
		"boot",
	} {
		text, err := serial.expect(ctx, 2*e2e.Bound, "grub>")
		if err != nil {
			return err
		}
		if strings.Contains(text, "error:") {
			return fmt.Errorf("the stick's GRUB refuses the line before %q:\n%s", line, text)
		}
		if err := serial.send(ctx, line+"\r"); err != nil {
			return err
		}
	}
	_, err := serial.expect(ctx, bootBound, "secureboot: Secure boot enabled")
	return err
}

// broken are the words that the installer shows once an install fails, the first where its initramfs
// finds no volume with its files.
var broken = []string{
	"Unable to find a medium containing a live file system",
	"An error occurred during installation", "there was a problem completing the installation",
}

// installs waits for the installer's reboot, which ends QEMU, and stops at an install that failed.
func (m *machine) installs(ctx context.Context) error {
	v := m.now()
	var failed error
	err := e2e.Poll(ctx, m.left(installBound), 5*time.Second, func(context.Context) error {
		ended, err := v.qemu.ended()
		if ended {
			failed = err
			return nil
		}
		text, _ := v.serial.since(0)
		for _, words := range broken {
			if strings.Contains(text, words) {
				failed = fmt.Errorf("the installer shows %q", words)
				return nil
			}
		}
		return errors.New("the installer goes on:\n" + last(text, 20))
	})
	return errors.Join(err, failed)
}

// bootHost boots the disk without the stick, and waits for sshd to take the answers' key.
func (m *machine) bootHost(ctx context.Context) error {
	m.stop() // the TPM's program, as QEMU has ended
	if err := m.start(ctx, false); err != nil {
		return err
	}
	return m.wait(ctx, bootBound, 5*time.Second, func(ctx context.Context) error {
		return m.on(ctx, e2e.Bound/2, "true").Exits(0)
	})
}

// firstBoot waits for cloud-init's end, whose last commands are ws's update and setup, and prints
// their output.
func (m *machine) firstBoot(ctx context.Context) error {
	var state error
	err := m.wait(ctx, setupBound, 15*time.Second, func(ctx context.Context) error {
		// Its exit code tells the state too, so the state alone is read.
		r := m.on(ctx, e2e.Bound, "cloud-init status --format json || true")
		if err := r.Exits(0); err != nil {
			return err
		}
		ended, err := firstBootEnded(r.Stdout)
		if ended {
			state = err
			return nil
		}
		return err
	})
	if out := m.on(ctx, e2e.Bound, "cat /var/log/cloud-init-output.log"); out.Code == 0 {
		fmt.Println(out.Text())
	}
	return errors.Join(err, state)
}

// firstBootEnded reads cloud-init's state, and says whether its boot is over. The error says how a
// boot failed, or that it goes on.
func firstBootEnded(text string) (bool, error) {
	var state struct {
		Status string   `json:"status"`
		Errors []string `json:"errors"`
	}
	if err := json.Unmarshal([]byte(text), &state); err != nil {
		return false, fmt.Errorf("cloud-init's status: %w", err)
	}
	switch {
	case state.Status == "error" || len(state.Errors) > 0:
		return true, fmt.Errorf("cloud-init ended as %s: %q", state.Status, state.Errors)
	case state.Status == "done":
		return true, nil
	default:
		return false, fmt.Errorf("cloud-init is %s", state.Status)
	}
}

// consoleLogin logs in on the console by the answers' password, as a person at the machine does.
func (m *machine) consoleLogin(ctx context.Context, password string) error {
	hvc0 := m.now().hvc0
	if err := hvc0.login(ctx, m.left(e2e.Bound), password); err != nil {
		return err
	}
	text, err := hvc0.run(ctx, m.left(e2e.Bound), "echo uid-$(id -u)")
	if err == nil && !strings.Contains(text, "uid-0") {
		err = fmt.Errorf("the console's shell is not root's:\n%s", text)
	}
	return errors.Join(err, hvc0.send(ctx, "exit\r"))
}

// login logs root in, from the prompt that getty shows again at Enter.
func (c *console) login(ctx context.Context, bound time.Duration, password string) error {
	_, c.seen = c.since(c.seen)
	for _, step := range []struct{ send, want string }{{"\r", "login:"}, {"root\r", "Password:"}} {
		if err := c.send(ctx, step.send); err != nil {
			return err
		}
		if _, err := c.expect(ctx, bound, step.want); err != nil {
			return err
		}
	}
	if err := c.send(ctx, password+"\r"); err != nil {
		return err
	}
	return c.answers(ctx, bound)
}

// answers waits for the console's shell, which may drop what is typed while it starts. The next run
// then gives nothing that the console showed before the shell.
func (c *console) answers(ctx context.Context, bound time.Duration) error {
	return e2e.Poll(ctx, bound, e2e.Step, func(ctx context.Context) error {
		_, err := c.run(ctx, 10*time.Second, "true")
		return err
	})
}

// reboots reboots the host once, and waits for another boot that has started all it starts.
func (m *machine) reboots(ctx context.Context) error {
	const bootID = "cat /proc/sys/kernel/random/boot_id"
	before := m.on(ctx, m.left(e2e.Bound), bootID)
	if err := before.Exits(0); err != nil {
		return err
	}
	// ssh exits 255 where the host closes the connection before the command's end.
	if r := m.on(ctx, m.left(e2e.Bound), "systemctl reboot"); r.Code != 255 {
		if err := r.Exits(0); err != nil {
			return err
		}
	}
	if err := m.wait(ctx, bootBound, 5*time.Second, func(ctx context.Context) error {
		r := m.on(ctx, e2e.Bound, bootID)
		if err := r.Exits(0); err != nil {
			return err
		}
		if r.Text() == before.Text() {
			return errors.New("the host still runs the boot before")
		}
		return nil
	}); err != nil {
		return err
	}
	// The doctor names a unit that failed, so a degraded state is no failure here.
	return m.on(ctx, m.left(2*readBound), "systemctl is-system-running --wait || true").Exits(0)
}

// TestFirstBootEnded wants the end of a boot told from one that goes on, and a failed one's errors.
func TestFirstBootEnded(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		text  string
		ended bool
		want  string
	}{
		{`{"status": "running", "errors": []}`, false, "cloud-init is running"},
		{`{"status": "done", "extended_status": "done", "errors": []}`, true, ""},
		{`{"status": "error", "errors": ["scripts_user failed"]}`, true, `cloud-init ended as error: ["scripts_user failed"]`},
		{``, false, "cloud-init's status: unexpected end of JSON input"},
	} {
		t.Run(c.want, func(t *testing.T) {
			t.Parallel()
			ended, err := firstBootEnded(c.text)
			got := ""
			if err != nil {
				got = err.Error()
			}
			if ended != c.ended || got != c.want {
				t.Errorf("got %t, %q, want %t, %q", ended, got, c.ended, c.want)
			}
		})
	}
}
