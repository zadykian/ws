package host

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// The real machine's check 35: the host's services keep up under a guest's load. Its weights and
// scores need no load, so they run beside the priorities' cases.

// cgroupRoot is where the kernel mounts cgroup2.
const cgroupRoot = "/sys/fs/cgroup"

// weights checks each slice's CPU weight and memory.low, the part of the RAM that it keeps. Without
// the mount's option memory_recursiveprot, the slice's memory.low protects nothing under it.
func weights(t *testing.T) {
	t.Helper()
	for _, slice := range []struct {
		name string
		part int64
	}{{"system.slice", 8}, {"docker.slice", 16}} {
		dir := cgroupRoot + "/" + slice.name
		e2e.Check(t, "35 "+slice.name+" weighs 1000", fileIs(dir+"/cpu.weight", "1000"))
		e2e.Check(t, fmt.Sprintf("35 %s keeps 1/%d of the RAM", slice.name, slice.part),
			func(context.Context) error { return keeps(dir+"/memory.low", slice.part) })
	}
	e2e.Check(t, "35 the slices' memory.low reaches their services", func(ctx context.Context) error {
		options, err := text(ctx, "findmnt", "-no", "OPTIONS", cgroupRoot)
		if err != nil {
			return err
		}
		if !slices.Contains(strings.Split(options, ","), "memory_recursiveprot") {
			return fmt.Errorf("cgroup2 is mounted with %s, no memory_recursiveprot", options)
		}
		return nil
	})
}

// keeps holds where the file's memory.low is the part of /proc/meminfo's MemTotal, within a MiB, as
// the kernel keeps whole pages.
func keeps(file string, part int64) error {
	low, err := number(file)
	if err != nil {
		return err
	}
	total, err := memTotal()
	if err != nil {
		return err
	}
	want := total * 1024 / part
	if off := low - want; off > 1<<20 || off < -(1<<20) {
		return fmt.Errorf("memory.low is %d bytes, want 1/%d of the RAM, %d", low, part, want)
	}
	return nil
}

// number reads the file's one integer.
func number(file string) (int64, error) {
	data, err := os.ReadFile(file) //nolint:gosec // a file of the kernel's that the case names
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
}

// memTotal reads /proc/meminfo's MemTotal, in kB.
func memTotal() (int64, error) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, err
	}
	for line := range strings.Lines(string(data)) {
		if fields := strings.Fields(line); len(fields) > 1 && fields[0] == "MemTotal:" {
			return strconv.ParseInt(fields[1], 10, 64)
		}
	}
	return 0, fmt.Errorf("/proc/meminfo holds no MemTotal")
}

// daemons gives UNIT=MAINPID for tailscaled, dockerd, the collector and acng. It adds charon and
// each of ws's daemons that runs, then CONTAINER=PID for each of SigNoz's that runs, sorted.
func daemons(ctx context.Context) ([]string, error) {
	running, err := text(ctx, "systemctl", "list-units", "--type=service", "--state=running", "--no-legend",
		"--plain", "ws-*", "strongswan.service")
	if err != nil {
		return nil, err
	}
	units := []string{"tailscaled.service", "docker.service", "otelcol-contrib.service", "apt-cacher-ng.service"}
	for line := range strings.Lines(running) {
		if fields := strings.Fields(line); len(fields) > 0 {
			units = append(units, fields[0])
		}
	}
	var held []string
	for _, unit := range units {
		pid, err := text(ctx, "systemctl", "show", "-p", "MainPID", "--value", unit)
		if err != nil {
			return nil, err
		}
		held = append(held, unit+"="+pid)
	}
	ids, err := text(ctx, "docker", "ps", "-q", "--filter", "label=com.docker.compose.project=signoz")
	if err != nil {
		return nil, err
	}
	if ids != "" {
		pids, err := text(ctx, append([]string{"docker", "inspect", "-f", "{{.Name}}={{.State.Pid}}"},
			strings.Fields(ids)...)...)
		if err != nil {
			return nil, err
		}
		held = append(held, strings.Split(pids, "\n")...)
	}
	slices.Sort(held)
	return held, nil
}

// scored holds where each daemon runs at the OOM score -500. A guest's filler holds near all the
// RAM, so the kernel takes it at any daemon's score: this reads the scores themselves.
func scored(ctx context.Context) error {
	held, err := daemons(ctx)
	if err != nil {
		return err
	}
	for _, line := range held {
		name, pid, _ := strings.Cut(line, "=")
		score, err := os.ReadFile("/proc/" + pid + "/oom_score_adj") //nolint:gosec // a process's score
		if err != nil {
			return fmt.Errorf("%s has no process %s", name, pid)
		}
		if got := strings.TrimSpace(string(score)); got != "-500" {
			return fmt.Errorf("%s holds the OOM score %s, want -500", name, got)
		}
	}
	return nil
}
