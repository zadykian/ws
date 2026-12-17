package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// Check 35 under a guest's load: review holds the runner's every core and its RAM, as a guest of
// the default size does. It loads each CPU, then fills the RAM till the kernel ends its filler, and
// the host's services must answer and live on.

const (
	// loaded is the guest that the cases load.
	loaded = "review"
	// loadSettle is how long a load runs before a probe reads under it.
	loadSettle = 10 * time.Second
	// loadBound bounds a load, which a pkill ends before it.
	loadBound = 3 * time.Minute
	// ramBound bounds the filler of the RAM, whose end the kernel's OOM killer makes.
	ramBound = 11 * time.Minute
	// pressureUnit is the transient unit of the load in system.slice.
	pressureUnit = "pressure-load.service"
)

// cpuLoad is a script of a yes a CPU, which a pkill of its yes ends.
const cpuLoad = `for i in $(seq "$(nproc)"); do yes ws-pressure >/dev/null & done; wait`

// tookKill matches the kernel's line of the OOM killer that ends a tail.
var tookKill = regexp.MustCompile(`Killed process [0-9]+ \(tail\)`)

// hostProbes are the probes of the host's services: SigNoz's UI, and the guests' list, which asks
// Incus.
var hostProbes = []struct {
	name string
	args []string
}{
	{"signoz", []string{"curl", "-fsS", "-o", "/dev/null", "http://127.0.0.1:3301"}},
	{"guests", []string{ws, "ubuntu", "host", "guests", "list"}},
}

// pressure loads review's CPUs, then system.slice's beside them, then its RAM.
func pressure(t *testing.T) {
	t.Helper()
	idle := map[string]time.Duration{}
	for _, p := range hostProbes {
		e2e.Check(t, "35 "+p.name+" answers idle", timed(idle, p.name, p.args))
	}
	ctx := t.Context()
	e2e.Cleanup(t, e2e.Bound, stopLoad)
	done := make(chan e2e.Result, 1)
	go func() {
		done <- e2e.Cmd{Args: []string{"incus", "exec", loaded, "--", "sh", "-c", cpuLoad}, Bound: loadBound}.Run(ctx)
	}()
	halt(t, settle(ctx, loadSettle))
	under := map[string]time.Duration{}
	for _, p := range hostProbes {
		e2e.Check(t, "35 "+p.name+" answers under "+loaded+"'s load", timed(under, p.name, p.args))
		e2e.Check(t, "35 "+p.name+" keeps up under "+loaded+"'s load", func(context.Context) error {
			return keptUp(p.name, idle, under)
		})
	}
	contend(t)
	stopLoad(ctx)
	<-done
	fill(t)
}

// timed is a case whose command exits 0, and whose time it keeps in took under name.
func timed(took map[string]time.Duration, name string, args []string) func(context.Context) error {
	return func(ctx context.Context) error {
		start := time.Now()
		if err := e2e.Run(ctx, args...).Exits(0); err != nil {
			return err
		}
		took[name] = time.Since(start)
		return nil
	}
}

// keptUp holds where the probe took under load twice its idle time and a second at most.
func keptUp(name string, idle, under map[string]time.Duration) error {
	before, after := idle[name], under[name]
	if before == 0 || after == 0 {
		return errors.New("a probe failed, so no time compares")
	}
	if after > 2*before+time.Second {
		return fmt.Errorf("took %dms under load, %dms idle", after.Milliseconds(), before.Milliseconds())
	}
	return nil
}

// contend loads system.slice as review is loaded, by a transient unit of a yes a CPU, and compares
// the two cgroups' CPU time over ten seconds. The probes alone would pass at any weight, as each
// asks for less than a CPU. Their weights 1000 and 100 give ten times, and none would give once.
func contend(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	// RuntimeMaxSec= ends the load where the test dies before it stops the unit.
	halt(t, e2e.Run(ctx, "systemd-run", "--quiet", "--collect", "--unit="+pressureUnit, "--slice=system.slice",
		"-p", "RuntimeMaxSec=60", "sh", "-c", cpuLoad).Exits(0))
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
		_ = loud(ctx, e2e.Bound, "systemctl", "stop", pressureUnit)
	})
	host, guest := cgroupRoot+"/system.slice/"+pressureUnit, cgroupRoot+"/lxc.payload."+loaded
	e2e.Check(t, "35 system.slice outweighs "+loaded+"'s load", func(ctx context.Context) error {
		if err := settle(ctx, 2*time.Second); err != nil {
			return err
		}
		h0, g0, err := usages(host, guest)
		if err != nil {
			return err
		}
		if err := settle(ctx, loadSettle); err != nil {
			return err
		}
		h1, g1, err := usages(host, guest)
		if err != nil {
			return err
		}
		if h1-h0 < 3*(g1-g0) {
			return fmt.Errorf("the host's load took %dµs of CPU and the guest's %dµs, want three times or more",
				h1-h0, g1-g0)
		}
		return nil
	})
	halt(t, loud(ctx, e2e.Bound, "systemctl", "stop", pressureUnit))
}

// usages gives the CPU time, in µs, of the two cgroups.
func usages(host, guest string) (int64, int64, error) {
	h, err := usage(host)
	if err != nil {
		return 0, 0, err
	}
	g, err := usage(guest)
	return h, g, err
}

// usage gives the usage_usec of the cgroup's cpu.stat.
func usage(cgroup string) (int64, error) {
	stat, err := os.ReadFile(cgroup + "/cpu.stat") //nolint:gosec // a cgroup's file that the case names
	if err != nil {
		return 0, err
	}
	for line := range strings.Lines(string(stat)) {
		if fields := strings.Fields(line); len(fields) == 2 && fields[0] == "usage_usec" {
			return strconv.ParseInt(fields[1], 10, 64)
		}
	}
	return 0, fmt.Errorf("%s/cpu.stat holds no usage_usec", cgroup)
}

// stopLoad ends review's yes, which ends the load's sh.
func stopLoad(ctx context.Context) {
	_ = e2e.Run(ctx, "incus", "exec", loaded, "--", "pkill", "-xf", "yes ws-pressure")
}

// fill fills review's RAM by a tail of /dev/zero till the kernel ends it, and each daemon of the
// host's must live on at its PID.
func fill(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	before, err := daemons(ctx)
	halt(t, err)
	since := time.Now().Format(time.DateTime)
	// The kernel ends it, so it exits non-zero. The bound ends a guest whose cap the RAM outlasts.
	_ = e2e.Cmd{Args: []string{"incus", "exec", loaded, "--", "tail", "/dev/zero"}, Bound: ramBound}.Run(ctx)
	_ = e2e.Run(ctx, "incus", "exec", loaded, "--", "pkill", "-xf", "tail /dev/zero")
	after, err := daemons(ctx)
	halt(t, err)
	e2e.Check(t, "35 the kernel ends "+loaded+"'s tail",
		holds(tookKill, "journalctl", "-k", "-q", "--no-pager", "--since", since))
	e2e.Check(t, "35 each daemon of the host's lives on", func(context.Context) error {
		var gone []string
		for _, line := range before {
			if !slices.Contains(after, line) {
				gone = append(gone, line)
			}
		}
		if len(gone) > 0 {
			return fmt.Errorf("these died or run at a new PID: %s", strings.Join(gone, " "))
		}
		return nil
	})
}

// settle waits for d, and fails where the test ends first.
func settle(ctx context.Context, d time.Duration) error {
	pause(ctx, time.Now().Add(d))
	return ctx.Err()
}
