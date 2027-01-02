package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

// runNvidiaCheck runs the command of the doctor's check gpu on m, over the tree's specs. The command
// plans no unit, so it reaches no systemd.
func runNvidiaCheck(t *testing.T, m *effecttest.Machine) (int, string, string) {
	t.Helper()
	roles, err := filepath.Abs(rolesDir)
	if err != nil {
		t.Fatal(err)
	}
	return runNvidiaCheckOn(m, roles)
}

// runNvidiaCheckOn is runNvidiaCheck over the specs below roles.
func runNvidiaCheckOn(m *effecttest.Machine, roles string) (int, string, string) {
	p := clitest.WithEnv(fakeProcess(), map[string]string{"WS_ROLES": roles})
	p.Machine = m
	return runWs(p, "", "ubuntu", "host", "nvidia", "check")
}

// unitOff returns why a run says that the host's unit is off on m, or "" where no such line comes.
func unitOff(t *testing.T, m *effecttest.Machine, unit string) string {
	t.Helper()
	out := &effecttest.Out{}
	units := loadHost(t, kind.Env{M: m, Out: out}, values.DefaultHost())
	_, _ = planned(t, units, unit) // a unit that is on may fail its plan here, as m holds its facts alone
	for _, line := range out.Lines {
		if why, off := strings.CutPrefix(line, "say: "+unit+": off on this machine, as "); off {
			return why
		}
	}
	return ""
}

// The check passes with the note where the driver's unit is off, for the reason that a setup's run
// gives, and there alone.
func TestNvidiaCheckIsOffWhereTheDriverIs(t *testing.T) {
	t.Parallel()
	virtio := effecttest.NewMachine()
	withPCI(virtio, "0000:00:01.0", "0x030000", "0x1af4")
	card := withNvidia()
	card.Results["nvidia-smi"], card.Packages = effecttest.Result{}, effecttest.Packages{}
	for name, tc := range map[string]struct {
		m   *effecttest.Machine
		off bool
	}{
		"no PCI devices":   {effecttest.NewMachine(), true},
		"virtio's display": {virtio, true},
		"the card":         {card, false},
	} {
		why := unitOff(t, tc.m, "packages/nvidia")
		if (why != "") != tc.off {
			t.Errorf("%s: the unit is off as %q, want off %t", name, why, tc.off)
		}
		want := "nvidia: nvidia-smi reads the card\n"
		if why != "" {
			want = "nvidia: off on this machine, as " + why + "\n"
		}
		if status, stdout, stderr := runNvidiaCheck(t, tc.m); status != 0 || stdout != want || stderr != "" {
			t.Errorf("%s: status %d, stdout %q, stderr %q; want 0 and %q", name, status, stdout, stderr, want)
		}
	}
}

// While a driver waits for its reboot, the check fails with the words of the unit that warns of it.
func TestNvidiaCheckNamesTheRebootThatASetupWarnsOf(t *testing.T) {
	t.Parallel()
	m, out := withNvidia(), &effecttest.Out{}
	m.Packages = effecttest.Packages{nvidiaSMI: {Version: "595.91.07-0ubuntu0.26.04.2", Status: "ii"}}
	m.Files[moduleVersion] = []byte("595.58.03\n")
	if _, err := planned(t, loadHost(t, kind.Env{M: m, Out: out}, values.DefaultHost()), "state/nvidia-reboot"); err != nil || len(out.Lines) != 1 {
		t.Fatalf("the unit said %q, %v; want its warning", out.Lines, err)
	}
	status, stdout, stderr := runNvidiaCheck(t, m)
	why := strings.TrimSuffix(stdout, "\n")
	if status != 1 || !strings.HasSuffix(why, "Reboot to load it.") || !strings.HasPrefix(out.Lines[0], "warn: "+why) || stderr != "" {
		t.Errorf("status %d, stdout %q, stderr %q; want 1 and the reboot of %q", status, stdout, stderr, out.Lines[0])
	}
}

func TestNvidiaCheckFailsWhereNvidiaSmiDoes(t *testing.T) {
	t.Parallel()
	m := withNvidia()
	m.Packages = effecttest.Packages{}
	m.Results["nvidia-smi"] = effecttest.Result{Out: []byte("No devices were found\n"), Err: effecttest.ExitError(6)}
	if status, stdout, _ := runNvidiaCheck(t, m); status != 1 || !strings.HasSuffix(stdout, " No devices were found\n") {
		t.Errorf("status %d, stdout %q; want 1 and nvidia-smi's reason", status, stdout)
	}
}

// A new branch of the driver is one edit of the spec: the check asks for the package, the module and
// the card that the spec names.
func TestNvidiaCheckFollowsTheSpec(t *testing.T) {
	t.Parallel()
	const spec = `[state.nvidia-reboot]
when = { side = "host", gpu_vendor = "0x10de" }
reboot = { module = "nvidia_next", package = "driver-600" }
`
	for name, tc := range map[string]struct {
		spec, stdout, stderr string
		status               int
	}{
		"another branch": {spec: spec, status: 1,
			stdout: "the kernel runs the module nvidia_next at 595.91.07, and driver-600 holds 600.10. Reboot to load it.\n"},
		"another module, not loaded": {spec: strings.Replace(spec, "nvidia_next", "nvidia_gone", 1), status: 1,
			stdout: "the kernel runs the module nvidia_gone at none, and driver-600 holds 600.10. Reboot to load it. " +
				"Where a reboot came since the install, modprobe nvidia_gone and journalctl -k say why it did not load.\n"},
		"another card": {spec: strings.Replace(spec, "0x10de", "0x1002", 1),
			stdout: "nvidia: off on this machine, as its gpu_vendor is not \"0x1002\"\n"},
		"no reboot state": {spec: "[state.nvidia-reboot]\nlinger = \"root\"\n", status: 1,
			stderr: `the specs hold no reboot state "state/nvidia-reboot"`},
		"a spec that does not load": {spec: "[state.nvidia-reboot]\n", status: 1, stderr: "a state sets exactly one of"},
	} {
		roles := t.TempDir()
		dir := filepath.Join(roles, "nvidia")
		if err := os.Mkdir(dir, 0o750); err != nil {
			t.Fatal(err)
		}
		for file, text := range map[string]string{"units.toml.tmpl": tc.spec, "mise.host.toml": ""} {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		m := withNvidia()
		m.Packages = effecttest.Packages{"driver-600": {Version: "600.10-0ubuntu1", Status: "ii"}}
		m.Files["/sys/module/nvidia_next/version"] = []byte("595.91.07\n")
		status, stdout, stderr := runNvidiaCheckOn(m, roles)
		if status != tc.status || stdout != tc.stdout || !strings.Contains(stderr, tc.stderr) || (tc.stderr == "") != (stderr == "") {
			t.Errorf("%s: status %d, stdout %q, stderr %q; want %d, %q and %q", name, status, stdout, stderr, tc.status, tc.stdout, tc.stderr)
		}
	}
}

func TestNvidiaCheckFailsWithoutTheSpecs(t *testing.T) {
	t.Parallel()
	status, stdout, stderr := runNvidiaCheckOn(effecttest.NewMachine(), filepath.Join(t.TempDir(), "gone"))
	if status != 1 || stdout != "" || !strings.Contains(stderr, "the specs: ") {
		t.Errorf("status %d, stdout %q, stderr %q; want 1 and the load's error", status, stdout, stderr)
	}
}
