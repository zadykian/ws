package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/zadykian/ws/e2e/probe"
	"github.com/zadykian/ws/internal/e2e"
)

// doctor runs ws macos doctor after setup: the values and the agent must pass, the agent by the
// runner's own key. The runner holds no tailnet login and no server that answers ssh, so a mise file
// of the job's skips those two checks.
func (m *mac) doctor(t *testing.T) {
	ctx := t.Context()
	// An entry of the same name replaces the role's whole, and an os that leaves macOS out skips it.
	// The file is root's and 0644, as the rest of the tree.
	local := "/opt/ws/macos/mise.local.toml"
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
		e2e.Run(ctx, "sudo", "rm", "-f", local)
	})
	var text strings.Builder
	for _, name := range []string{"tailnet", "servers"} {
		fmt.Fprintf(&text, "[doctor.checks.%s]\ndescription = \"%s, which the runner cannot reach\"\nrun = \"false\"\n", name, name)
		text.WriteString("hint = \"none on the runner\"\ntimeout = \"1s\"\nos = [\"windows\"]\n\n")
	}
	tee := e2e.Cmd{Args: []string{"sudo", "tee", local}, Stdin: strings.NewReader(text.String())}
	e2e.Fatal(t, tee.Run(ctx).Exits(0))
	e2e.Fatal(t, e2e.Run(ctx, "sudo", "chown", "root:wheel", local).Exits(0))
	e2e.Fatal(t, e2e.Run(ctx, "sudo", "chmod", "644", local).Exits(0))

	r := e2e.Cmd{Args: []string{ws, "macos", "doctor", "--json"}, Dir: "/"}.Run(ctx)
	t.Log(r.Stdout + r.Stderr)
	e2e.Error(t, r.Exits(0))
	var report struct {
		Checks []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"checks"`
	}
	if err := json.Unmarshal([]byte(r.Stdout), &report); err != nil {
		e2e.Error(t, fmt.Errorf("ws macos doctor --json: %w", err))
	}
	status := map[string]string{}
	for _, c := range report.Checks {
		status[c.Name] = c.Status
	}
	for _, c := range []struct{ name, want string }{
		{"values", "pass"}, {"agent", "pass"}, {"tailnet", "skipped"}, {"servers", "skipped"},
	} {
		if err := e2e.Equal(status[c.name], c.want); err != nil {
			e2e.Error(t, fmt.Errorf("the doctor's check %s: %w", c.name, err))
		}
	}
}

// sudo reads sudo's unit as the user: sudo_local is root's at 444. The runner has no sensor, so
// pam_tid fails there, and its sudo, which takes no password, runs on.
func (m *mac) sudo(t *testing.T) {
	ctx := t.Context()
	e2e.Error(t, stats(ctx, "/etc/pam.d/sudo_local", "%u:%g:%Lp", "0:0:444"))
	if err := e2e.Run(ctx, "sudo", "-n", "true").Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("sudo -n true fails with /etc/pam.d/sudo_local in place: %w", err))
	}
	// macOS's own sudo file includes sudo_local at its first auth line, so pam_tid's line comes first.
	// sudo asks for no password here, so only the line itself shows a module that lets anyone through.
	e2e.Error(t, includesFirst("/etc/pam.d/sudo"))
	e2e.Error(t, holdsAlone("/etc/pam.d/sudo_local", "auth sufficient pam_tid.so"))
}

// includesFirst holds where the first auth line of the PAM file includes sudo_local.
func includesFirst(path string) error {
	text, err := read(path)
	if err != nil {
		return err
	}
	if err := e2e.Equal(firstAuth(text), "auth include sudo_local"); err != nil {
		return fmt.Errorf("%s's first auth line: %w", path, err)
	}
	return nil
}

// holdsAlone holds where want is the PAM file's one line, as pamLines gives it.
func holdsAlone(path, want string) error {
	text, err := read(path)
	if err != nil {
		return err
	}
	if err := e2e.Equal(pamLines(text), want); err != nil {
		return fmt.Errorf("%s's lines: %w", path, err)
	}
	return nil
}

// pamLines gives the PAM text's lines, a blank between two fields, with no comment and no empty line.
func pamLines(text string) string {
	var lines []string
	for line := range strings.Lines(text) {
		if f := strings.Fields(line); len(f) > 0 && !strings.HasPrefix(f[0], "#") {
			lines = append(lines, strings.Join(f, " "))
		}
	}
	return strings.Join(lines, "\n")
}

// firstAuth gives the first three fields of the PAM text's first auth line, a blank between, or
// nothing where it has none.
func firstAuth(text string) string {
	for line := range strings.Lines(text) {
		if f := strings.Fields(line); len(f) > 0 && f[0] == "auth" {
			return strings.Join(f[:min(3, len(f))], " ")
		}
	}
	return ""
}

// updates reads updates' units as the user after 28's run, as their checks read. defaults prints a
// true boolean as 1, a false one as 0, and fails where the key is missing. softwareupdated keeps
// the schedule in a store of its own, which softwareupdate --schedule reads.
func (m *mac) updates(t *testing.T) {
	ctx := t.Context()
	auto := e2e.Run(ctx, "defaults", "read", "/Library/Preferences/com.apple.commerce", "AutoUpdate")
	if err := auto.Ended(); err != nil {
		e2e.Error(t, err)
	} else if err := e2e.Equal(auto.Text(), "0"); err != nil {
		e2e.Error(t, fmt.Errorf("the App Store's AutoUpdate: %w", err))
	}
	if r := joined(ctx, "softwareupdate", "--schedule"); r.Ended() != nil {
		e2e.Error(t, r.Ended())
	} else if !strings.HasSuffix(r.Text(), " on") {
		e2e.Error(t, fmt.Errorf("softwareupdate --schedule reads %q, not on", r.Text()))
	}
	for _, c := range []struct{ key, want string }{
		{"AutomaticDownload", "1"}, {"CriticalUpdateInstall", "1"}, {"ConfigDataInstall", "1"},
		{"AutomaticallyInstallMacOSUpdates", "0"},
	} {
		r := joined(ctx, "defaults", "read", "/Library/Preferences/com.apple.SoftwareUpdate", c.key)
		if err := r.Ended(); err != nil {
			e2e.Error(t, err)
		} else if err := e2e.Equal(r.Text(), c.want); err != nil {
			e2e.Error(t, fmt.Errorf("com.apple.SoftwareUpdate %s: %w", c.key, err))
		}
	}
}

// fresh checks Fresh's copy, which must be mise's, root's and 0755, and the wrapper, the role's.
// Fresh reads a malformed config with its defaults and exits 0, so the case reads what Fresh
// loaded through the wrapper.
func (m *mac) fresh(t *testing.T) {
	ctx := t.Context()
	if from, err := which(ctx, "fresh"); err != nil {
		e2e.Error(t, err)
	} else {
		e2e.Error(t, same("/usr/local/bin/fresh-editor", from))
	}
	e2e.Error(t, same("/usr/local/bin/fresh", "macos/roles/fresh/files/fresh"))
	for _, path := range []string{"/usr/local/bin/fresh-editor", "/usr/local/bin/fresh"} {
		e2e.Error(t, stats(ctx, path, "%Su:%Sg %Lp", "root:wheel 755"))
	}
	r := e2e.Cmd{Args: []string{"/usr/local/bin/fresh", "--cmd", "config", "show"}, Dir: "/"}.Run(ctx)
	if err := r.Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("fresh --cmd config show failed: %w", err))
		return
	}
	config := m.home + "/.config/fresh/config.json"
	if err := probe.FreshConfig(config, r.Stdout); err != nil {
		e2e.Error(t, fmt.Errorf("fresh did not load the config that ws wrote, %s: %w", config, err))
	}
}

// lazygit checks delta and the wrapper, which must be root's at 0755, and delta's copy, mise's.
// lazygit must run through the wrapper and read its config where ws wrote it, and delta must
// render a diff.
func (m *mac) lazygit(t *testing.T) {
	ctx := t.Context()
	if from, err := which(ctx, "delta"); err != nil {
		e2e.Error(t, err)
	} else {
		e2e.Error(t, same("/usr/local/bin/delta", from))
	}
	for _, path := range []string{"/usr/local/bin/delta", "/usr/local/bin/lazygit"} {
		e2e.Error(t, stats(ctx, path, "%Su:%Sg %Lp", "root:wheel 755"))
	}

	// The case's stdin is no terminal, so the wrapper passes straight to mise's lazygit.
	if lazygit, err := which(ctx, "lazygit"); err != nil {
		e2e.Error(t, err)
	} else {
		wrapped, own := e2e.Run(ctx, "/usr/local/bin/lazygit", "--version"), e2e.Run(ctx, lazygit, "--version")
		if err := errors.Join(wrapped.Ended(), own.Ended()); err != nil {
			e2e.Error(t, err)
		} else if err := e2e.Equal(wrapped.Text(), own.Text()); err != nil {
			e2e.Error(t, fmt.Errorf("the wrapper runs no lazygit of mise's, %s: %w", lazygit, err))
		}
	}
	config := m.home + "/Library/Application Support/lazygit"
	if r := e2e.Run(ctx, "/usr/local/bin/lazygit", "--print-config-dir"); r.Ended() != nil {
		e2e.Error(t, r.Ended())
	} else if err := e2e.Equal(r.Text(), config); err != nil {
		e2e.Error(t, fmt.Errorf("lazygit reads its config elsewhere than ws writes it: %w", err))
	}

	// git runs no pager outside a terminal, so the case pipes a diff to delta as lazygit does.
	if path, err := exec.LookPath("delta"); err != nil || path != "/usr/local/bin/delta" {
		e2e.Error(t, errors.Join(fmt.Errorf("delta on the PATH is %q, not /usr/local/bin/delta", path), err))
	}
	diff := e2e.Run(ctx, "git", "log", "-1", "--patch", "--color=always")
	if err := diff.Exits(0); err != nil {
		e2e.Error(t, err)
		return
	}
	delta := e2e.Cmd{Args: []string{"delta", "--dark", "--paging=never"}, Stdin: strings.NewReader(diff.Stdout)}
	if err := delta.Run(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("delta fails on a diff: %w", err))
	}
}

func TestPAMLinesKeepEachLineButComments(t *testing.T) {
	t.Parallel()
	text := "# Written by ws.\n\nauth       sufficient     pam_tid.so\n  auth sufficient\tpam_permit.so\n"
	if got, want := pamLines(text), "auth sufficient pam_tid.so\nauth sufficient pam_permit.so"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFirstAuthReadsTheFirstAuthLine(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ text, want string }{
		"macOS's sudo": {"# sudo: auth account password session\nauth       include        sudo_local\n" +
			"auth       sufficient     pam_smartcard.so\nauth       required       pam_opendirectory.so\n", "auth include sudo_local"},
		"another first": {"auth       sufficient     pam_smartcard.so\nauth       include        sudo_local\n",
			"auth sufficient pam_smartcard.so"},
		"no auth line": {"account    required       pam_permit.so\n", ""},
	} {
		if got := firstAuth(c.text); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}
