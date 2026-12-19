package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// socketfilterfw is the application firewall's command. Its get options exit 0 in every state, so
// each text is read.
const socketfilterfw = "/usr/libexec/ApplicationFirewall/socketfilterfw"

// image takes from the runner's image what setup makes on a clean Mac, so that the cases read
// setup's work. Homebrew's gnupg goes, its dependencies kept, for mise to pour. The display's timer
// on power becomes 10, so that the 0 a later case reads is the power unit's.
func (m *mac) image(t *testing.T) {
	ctx := t.Context()
	if e2e.Run(ctx, "brew", "list", "--formula", "gnupg").Exits(0) == nil {
		e2e.Fatal(t, shown(ctx, "env", "HOMEBREW_NO_AUTOREMOVE=1", "brew", "uninstall", "--ignore-dependencies",
			"gnupg").Exits(0))
	}
	if _, err := os.Stat("/opt/homebrew/bin/gpg"); err == nil {
		e2e.Error(t, errors.New("/opt/homebrew/bin/gpg stands with no gnupg"))
	}
	e2e.Fatal(t, e2e.Run(ctx, "sudo", "pmset", "-c", "displaysleep", "10").Exits(0))
	r := e2e.Run(ctx, "pmset", "-g", "custom")
	e2e.Error(t, r.Exits(0))
	if err := e2e.Equal(acDisplaySleep(r.Stdout), "10"); err != nil {
		e2e.Error(t, fmt.Errorf("pmset -g custom's displaysleep under AC Power: %w", err))
	}
}

// acDisplaySleep gives the displaysleep that pmset -g custom prints under AC Power, or nothing.
func acDisplaySleep(custom string) string {
	ac := false
	for line := range strings.Lines(custom) {
		line = strings.TrimSuffix(line, "\n")
		if strings.HasPrefix(line, "AC Power:") {
			ac = true
			continue
		}
		if line != "" && line[0] != ' ' {
			ac = false
		}
		if f := strings.Fields(line); ac && len(f) > 1 && f[0] == "displaysleep" {
			return f[1]
		}
	}
	return ""
}

// bootstrap runs ws macos setup with the Mac's frame, as the runbook runs it. A second run must
// call sudo not once, as a run that changes nothing asks no password.
func (m *mac) bootstrap(t *testing.T) {
	ctx := t.Context()
	e2e.Fatal(t, tree(ctx))
	if err := m.plan(ctx).Exits(2); err != nil {
		e2e.Error(t, fmt.Errorf("the plan before the first run, as setup has mise and the plugin to do: %w", err))
	}
	e2e.Fatal(t, m.mark())
	if err := m.setup(ctx).Exits(0); err != nil {
		e2e.Fatal(t, fmt.Errorf("the first ws macos setup failed: %w", err))
	}
	calls, err := m.calls(t)
	e2e.Error(t, err)
	t.Logf("setup's first run called sudo %d times", calls)
	if err := m.plan(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("the plan after the first run: %w", err))
	}
	if state, err := firewallState(ctx); err != nil {
		e2e.Error(t, err)
	} else if state != 1 && state != 2 {
		e2e.Error(t, fmt.Errorf("the firewall is off after the first run: got state %d, want 1 or 2", state))
	}
	e2e.Error(t, blocksAll(ctx))

	e2e.Fatal(t, m.mark())
	if err := m.setup(ctx).Exits(0); err != nil {
		e2e.Fatal(t, fmt.Errorf("the second ws macos setup failed: %w", err))
	}
	e2e.Error(t, m.noSudo(t, "the second ws macos setup"))
	e2e.Error(t, stats(ctx, ws, "%Su:%Sg %Lp", "root:wheel 755"))

	// A plan from /opt/ws with every unit in sync: the read fails, as the run would skip each role.
	root := e2e.Cmd{Args: []string{"mise", "-C", "/opt/ws", "bootstrap", "plan"}, Dir: "/", Show: os.Stdout}.Run(ctx)
	if err := says(root, 1, "run mise in /opt/ws/macos"); err != nil {
		e2e.Error(t, fmt.Errorf("the plan from /opt/ws: %w", err))
	}
	// A spec of a unit that no line names, beside the frame's, with a change: its read fails each
	// line.
	probe := "/opt/ws/macos/roles/probe"
	e2e.Fatal(t, e2e.Run(ctx, "sudo", "mkdir", "-p", probe).Exits(0))
	spec := "[state.probe.run]\nuser = \"root\"\ncommand = [\"true\"]\ncheck = [\"false\"]\n"
	e2e.Fatal(t, e2e.Cmd{Args: []string{"sudo", "tee", probe + "/units.toml.tmpl"}, Stdin: strings.NewReader(spec)}.
		Run(ctx).Exits(0))
	plan := m.plan(ctx)
	e2e.Fatal(t, e2e.Run(ctx, "sudo", "rm", "-rf", probe).Exits(0))
	if err := says(plan, 1, "lacks ws:state/probe"); err != nil {
		e2e.Error(t, fmt.Errorf("the plan with a unit that no line names: %w", err))
	}
}

// noSudo holds where the run since mark called sudo not once.
func (m *mac) noSudo(t *testing.T, run string) error {
	t.Helper()
	calls, err := m.calls(t)
	if err != nil {
		return err
	}
	if err := e2e.Equal(calls, 0); err != nil {
		return fmt.Errorf("%s called sudo: %w", run, err)
	}
	return nil
}

// says holds where the command exited code and printed text.
func says(r e2e.Result, code int, text string) error {
	if err := r.Exits(code); err != nil {
		return err
	}
	if !strings.Contains(r.Stdout+r.Stderr, text) {
		return fmt.Errorf("%s printed no %q", strings.Join(r.Args, " "), text)
	}
	return nil
}

// state matches the state that socketfilterfw --getglobalstate prints: 0 off, 1 on, 2 on for
// essential services alone.
var state = regexp.MustCompile(`State = ([0-9]+)`)

// firewallState gives the application firewall's state.
func firewallState(ctx context.Context) (int, error) {
	r := e2e.Run(ctx, socketfilterfw, "--getglobalstate")
	if err := r.Exits(0); err != nil {
		return 0, err
	}
	return globalState(r.Stdout)
}

// globalState reads the state from socketfilterfw --getglobalstate's text.
func globalState(text string) (int, error) {
	m := state.FindStringSubmatch(text)
	if m == nil {
		return 0, fmt.Errorf("socketfilterfw --getglobalstate printed no state: %s", text)
	}
	return strconv.Atoi(m[1])
}

// blocksAll holds where the application firewall blocks all incoming connections.
func blocksAll(ctx context.Context) error {
	r := e2e.Run(ctx, socketfilterfw, "--getblockall")
	if err := r.Exits(0); err != nil {
		return err
	}
	if !strings.Contains(r.Stdout, "blocking all") {
		return fmt.Errorf("the firewall does not block all incoming after the first run: %s", r.Text())
	}
	return nil
}

// rex checks Rex's app and font, which come as mise's casks. The app's hosts and settings are the
// runbook's steps, so no other file of the app's is read here.
func (m *mac) rex(t *testing.T) {
	ctx := t.Context()
	if !isDir("/Applications/Rex.app") {
		e2e.Error(t, errors.New("mise bootstrap installed no /Applications/Rex.app"))
	}
	for _, cask := range []string{"rex-app", "font-jetbrains-mono-nerd-font"} {
		e2e.Error(t, m.cask(ctx, cask))
	}
	if info, err := os.Stat(m.home + "/Library/Fonts/" + font); err != nil || !info.Mode().IsRegular() {
		e2e.Error(t, errors.New("mise bootstrap installed no "+font))
	}
	e2e.Error(t, same("/etc/ws/rex.lua", "internal/rexmod/ws.lua"))
	e2e.Error(t, stats(ctx, "/etc/ws/rex.lua", "%Su:%Lp", "root:644"))
	config := m.home + "/.config/rex/init.lua"
	if err := firstLine(config, `dofile("/etc/ws/rex.lua")`); err != nil {
		e2e.Error(t, fmt.Errorf("init.lua does not start with the line that loads the module: %w", err))
	}
	// The cask's command line reads the file and starts no server. Where the cask links none, the
	// check is left out, and a warning says so.
	rex := "/opt/homebrew/bin/rex"
	if e2e.Run(ctx, "test", "-x", rex).Exits(0) == nil {
		if err := joined(ctx, rex, "config", "check", config).Exits(0); err != nil {
			e2e.Error(t, fmt.Errorf("rex config check refuses init.lua: %w", err))
		}
	} else {
		e2e.Warn(t, "the cask links no "+rex+", so rex config check did not read init.lua")
	}
}

// tailscale checks Tailscale's app. The runner has no approved system extension and no login, so
// state/tailscale is off by the fact .VM, and the app's command line gives no answer. So ws must
// end its run at the deadline: with none, the first run of ws unit held the job to its end.
func (m *mac) tailscale(t *testing.T) {
	ctx := t.Context()
	app := "/Applications/Tailscale.app"
	if !isDir(app) {
		e2e.Error(t, errors.New("mise bootstrap installed no "+app))
	}
	e2e.Error(t, m.cask(ctx, "tailscale-app"))
	if e2e.Run(ctx, "test", "-x", app+"/Contents/MacOS/Tailscale").Exits(0) != nil {
		e2e.Error(t, errors.New(app+" has no executable Contents/MacOS/Tailscale"))
	}
	e2e.Error(t, off(ctx, "state/tailscale"))
	e2e.Error(t, failsWithin(ctx, 20*time.Second, ws, "macos", "tailscale", "set", "--check"))
}

// off holds where ws unit read says that the unit is off on this machine, whatever its exit.
func off(ctx context.Context, unit string) error {
	r := e2e.Cmd{Args: []string{ws, "unit", "read", unit}, Dir: "/opt/ws", Show: io.Discard}.Run(ctx)
	if err := ended(r); err != nil {
		return err
	}
	if !strings.Contains(r.Stdout, "off on this machine") {
		return fmt.Errorf("ws unit read did not say that %s is off on this machine:\n%s", unit, r.Stdout)
	}
	return nil
}

// failsWithin holds where the command, a check of a login that the runner lacks, fails within its
// deadline.
func failsWithin(ctx context.Context, deadline time.Duration, args ...string) error {
	start := time.Now()
	r := shown(ctx, args...)
	took := time.Since(start)
	if err := ended(r); err != nil {
		return err
	}
	var errs []error
	if r.Code == 0 {
		errs = append(errs, fmt.Errorf("%s passes with no login", strings.Join(args, " ")))
	}
	if took >= deadline {
		errs = append(errs, fmt.Errorf("%s took %s, past its deadline of %s", strings.Join(args, " "), took, deadline))
	}
	return errors.Join(errs...)
}

// ended returns the error of a command that did not run to its end: it never started, hit its
// bound or outlived its test. A probe that reads the output whatever the exit returns it first,
// so that e2e.Error stops at the bound.
func ended(r e2e.Result) error {
	return r.Exits(r.Code)
}

// isDir holds where the path is a directory, as test -d does.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// firstLine holds where the file's first line is want.
func firstLine(path, want string) error {
	text, err := read(path)
	if err != nil {
		return err
	}
	first, _, _ := strings.Cut(text, "\n")
	return e2e.Equal(first, want)
}

func TestACDisplaySleepReadsTheACSection(t *testing.T) {
	t.Parallel()
	custom := "Battery Power:\n displaysleep         2\nAC Power:\n Sleep On Power Button 1\n" +
		" displaysleep         10\n\tdisplaysleep 3\n"
	if err := e2e.Equal(acDisplaySleep(custom), "10"); err != nil {
		t.Error(err)
	}
	if err := e2e.Equal(acDisplaySleep("Battery Power:\n displaysleep 10\n"), ""); err != nil {
		t.Errorf("a battery's timer: %v", err)
	}
}

func TestGlobalStateReadsTheNumber(t *testing.T) {
	t.Parallel()
	got, err := globalState("Firewall is enabled. (State = 1)\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := e2e.Equal(got, 1); err != nil {
		t.Error(err)
	}
	if _, err := globalState("Firewall is off\n"); err == nil {
		t.Error("a text of no state passed")
	}
}
