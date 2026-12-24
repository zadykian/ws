package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// runNvidiaCheck runs the command of the doctor's check gpu on m.
func runNvidiaCheck(m *effecttest.Machine) (int, string, string) {
	p := fakeProcess()
	p.Machine = m
	return runWs(p, "", "ubuntu", "host", "nvidia", "check")
}

// unitOff returns why a run says that the host's unit is off on m, or "" where no such line comes.
func unitOff(t *testing.T, m *effecttest.Machine, unit string) string {
	t.Helper()
	out := &effecttest.Out{}
	steps := hostSteps(t, m, out)
	_, _ = planned(t, steps, unit) // a unit that is on may fail its plan here, as m holds its facts alone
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
		"no PCI devices":          {effecttest.NewMachine(), true},
		"virtio's display":        {virtio, true},
		"a container's host card": {containerWithCard(), true},
		"the card":                {card, false},
	} {
		why := unitOff(t, tc.m, "packages/nvidia")
		if (why != "") != tc.off {
			t.Errorf("%s: the unit is off as %q, want off %t", name, why, tc.off)
		}
		want := "nvidia: nvidia-smi reads the card\n"
		if why != "" {
			want = "nvidia: off on this machine, as " + why + "\n"
		}
		if status, stdout, stderr := runNvidiaCheck(tc.m); status != 0 || stdout != want || stderr != "" {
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
	if _, err := planned(t, hostSteps(t, m, out), "state/nvidia-reboot"); err != nil || len(out.Lines) != 1 {
		t.Fatalf("the unit said %q, %v; want its warning", out.Lines, err)
	}
	status, stdout, stderr := runNvidiaCheck(m)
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
	if status, stdout, _ := runNvidiaCheck(m); status != 1 || !strings.HasSuffix(stdout, " No devices were found\n") {
		t.Errorf("status %d, stdout %q; want 1 and nvidia-smi's reason", status, stdout)
	}
}
