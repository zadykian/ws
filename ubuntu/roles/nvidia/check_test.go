package nvidia

import (
	"context"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
)

// reboot stands in for the facts of the spec's reboot state, whose package moves with the branch.
var reboot = kind.RebootFacts{Module: "nvidia", Package: "nvidia-driver"}

// driver is a machine with the driver installed at 595.91.07, whose kernel runs it at loaded.
func driver(loaded string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Packages = effecttest.Packages{reboot.Package: {Version: "595.91.07-0ubuntu0.26.04.2", Status: "ii"}}
	if loaded != "" {
		m.Files["/sys/module/nvidia/version"] = []byte(loaded + "\n")
	}
	return m
}

func TestCheckSaysWhyTheDriverFails(t *testing.T) {
	t.Parallel()
	mismatch := effecttest.Result{Out: []byte("Failed to initialize NVML: Driver/library version mismatch\n"), Err: effecttest.ExitError(18)}
	for _, tc := range []struct {
		name, loaded string
		smi          effecttest.Result
		want         string
	}{
		{"a driver that works", "595.91.07", effecttest.Result{Out: []byte("a table\n")}, ""},
		{"an upgrade before its reboot", "595.58.03", mismatch,
			"the kernel runs the module nvidia at 595.58.03, and nvidia-driver holds 595.91.07. Reboot to load it."},
		{"an upgrade before its reboot, nvidia-smi up", "595.58.03", effecttest.Result{},
			"the kernel runs the module nvidia at 595.58.03, and nvidia-driver holds 595.91.07. Reboot to load it."},
		{"no module, before the first reboot or refused at it", "", mismatch,
			"the kernel runs the module nvidia at none, and nvidia-driver holds 595.91.07. Reboot to load it. " +
				"Where a reboot came since the install, modprobe nvidia and journalctl -k say why it did not load."},
		{"a card that is lost", "595.91.07", effecttest.Result{Out: []byte("No devices\nwere found\n"), Err: effecttest.ExitError(6)},
			"nvidia-smi fails: " + effecttest.ExitError(6).Error() + " No devices were found"},
	} {
		m := driver(tc.loaded)
		m.Results["nvidia-smi"] = tc.smi
		if got, err := Check(t.Context(), m, reboot); err != nil || got != tc.want {
			t.Errorf("%s: Check = %q, %v; want %q", tc.name, got, err, tc.want)
		}
	}
}

func TestCheckRunsNvidiaSmiWhereNoPackageIsInstalled(t *testing.T) {
	t.Parallel()
	m := driver("")
	m.Packages = effecttest.Packages{}
	m.Results["nvidia-smi"] = effecttest.Result{Err: os.ErrNotExist}
	if got, err := Check(t.Context(), m, reboot); err != nil || got != "nvidia-smi fails: file does not exist" {
		t.Errorf("Check = %q, %v; want nvidia-smi's own error", got, err)
	}
}

// wedged is a machine whose nvidia-smi no signal ends, as one that waits in the kernel.
type wedged struct {
	*effecttest.Machine
	end chan struct{}
}

func (w wedged) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if name == "nvidia-smi" {
		<-w.end
	}
	return w.Machine.Run(ctx, name, args...)
}

func TestCheckEndsWhereTheDriverHangs(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := wedged{driver("595.91.07"), make(chan struct{})}
		defer close(w.end)
		start := time.Now()
		got, err := Check(t.Context(), w, reboot)
		if err != nil || !strings.HasPrefix(got, "nvidia-smi did not end in 20s") || !strings.Contains(got, "journalctl -k") {
			t.Errorf("Check = %q, %v; want the bound and the read of the error named", got, err)
		}
		if took := time.Since(start); took != smiBound {
			t.Errorf("Check ended after %s, want %s", took, smiBound)
		}
	})
}

func TestCheckOfARunThatStopsIsAnError(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	m := driver("595.91.07")
	m.Results["nvidia-smi"] = effecttest.Result{Err: context.Canceled}
	if got, err := Check(ctx, m, reboot); err == nil || got != "" {
		t.Errorf("Check = %q, %v; want the stop's error alone", got, err)
	}
}

// mise ends a check at its timeout and says no reason, so the check's own bound comes first.
func TestDoctorsTimeoutStandsAboveTheBound(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("mise.host.toml")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Doctor struct {
			Checks map[string]struct {
				Timeout string `toml:"timeout"`
			} `toml:"checks"`
		} `toml:"doctor"`
	}
	if err := toml.Unmarshal(text, &c); err != nil {
		t.Fatal(err)
	}
	if got, err := time.ParseDuration(c.Doctor.Checks["gpu"].Timeout); err != nil || got <= smiBound {
		t.Errorf("the check gpu's timeout is %s, %v; want above %s", got, err, smiBound)
	}
}
