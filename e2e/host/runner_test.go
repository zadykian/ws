package host

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// aptBound bounds a run of apt-get, which downloads from mirrors that are at times slow.
const aptBound = 10 * time.Minute

// mainAlone sets the host up with main as its one guest, for the jobs of the fork groups alone.
var mainAlone = flag.Bool("main-alone", false, "list main alone in WS_INCUS_GUESTS, with no review, for TestCases")

// runner is what the cases learn of the runner as they go, which later cases read. That is the loop
// device of Incus's pool, and the first setup's output and start.
type runner struct {
	loop  string
	log   string
	since time.Time
}

// prepare makes the runner a new host, as the installer leaves one, before ws's first setup.
func prepare(t *testing.T) *runner {
	t.Helper()
	ctx := t.Context()
	// The runner's sudo keeps its environment, and its /etc/environment names its own directories,
	// which would send root's settings to the runner's home. Its apt takes a variant no machine has.
	t.Setenv("XDG_CONFIG_HOME", "")
	e2e.Fatal(t, os.Unsetenv("XDG_CONFIG_HOME"))
	e2e.Fatal(t, e2e.Run(ctx, "sed", "-i", "/^XDG_/d", "/etc/environment").Exits(0))
	conf, err := os.OpenFile("/etc/apt/apt.conf", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644) //nolint:gosec // apt's own mode
	e2e.Fatal(t, err)
	_, err = conf.WriteString("#clear APT::Architecture-Variants;\n")
	e2e.Fatal(t, err)
	e2e.Fatal(t, conf.Close())
	t.Setenv("HOME", "/root")
	t.Setenv("DEBIAN_FRONTEND", "noninteractive")
	purgeDocker(t)
	hubMirror(t)
	resetZram(t)
	key := rootKey(t)
	r := &runner{loop: poolDevice(t)}
	writeValues(t, r.loop, key)
	e2e.Fatal(t, aptState(ctx))
	// The tree must be root's alone, as setup's guard needs, and /opt and /usr/share too, for mise's.
	e2e.Fatal(t, e2e.Run(ctx, "chown", "-R", "0:0", "/opt/ws").Exits(0))
	e2e.Fatal(t, e2e.Run(ctx, "chmod", "-R", "go-w", "/opt/ws").Exits(0))
	e2e.Fatal(t, e2e.Run(ctx, "chmod", "go-w", "/opt", "/usr/share").Exits(0))
	return r
}

// purgeDocker removes the image's Docker, as ws installs its own; the purge leaves docker0. apt
// refuses a repository signed by two keys, so the image's sources of Docker and of git's PPA go.
// The image put plugins in Docker's directory past dpkg, which would keep it on the purge and warn.
func purgeDocker(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	e2e.Fatal(t, os.RemoveAll("/usr/libexec/docker/cli-plugins"))
	e2e.Fatal(t, loud(ctx, aptBound, "apt-get", "purge", "-y", "docker-ce", "docker-ce-cli", "containerd.io"))
	for _, dir := range []string{"/etc/docker", "/var/lib/docker", "/var/lib/containerd"} {
		e2e.Fatal(t, os.RemoveAll(dir))
	}
	sources, err := filepath.Glob("/etc/apt/sources.list.d/*")
	e2e.Fatal(t, err)
	for _, source := range sources {
		if info, err := os.Stat(source); err != nil || !info.Mode().IsRegular() {
			continue
		}
		text, err := os.ReadFile(source) //nolint:gosec // a source of apt's, which the glob listed
		e2e.Fatal(t, err)
		if strings.Contains(string(text), "download.docker.com") || strings.Contains(string(text), "git-core/ppa") {
			e2e.Fatal(t, os.Remove(source))
		}
	}
	e2e.Fatal(t, loud(ctx, aptBound, "apt-get", "update"))
}

// hubMirror has the host's Docker pull Docker Hub's images from Google's mirror first. Hub limits the
// pulls of an address, which runners share (.github/workflows/host.md#docker-hubs-limit).
func hubMirror(t *testing.T) {
	t.Helper()
	const dir = "/etc/docker/certs.d/docker.io"
	e2e.Fatal(t, e2e.Run(t.Context(), "install", "-d", "-m", "755", "/etc/docker", filepath.Dir(dir), dir).Exits(0))
	install := e2e.Cmd{Args: []string{"install", "-m", "644", "/dev/stdin", dir + "/hosts.toml"}, Stdin: strings.NewReader(hubHosts)}
	e2e.Fatal(t, install.Run(t.Context()).Exits(0))
}

// hubHosts gives the mirror a pull by digest and its lookup of referrers, which Docker else sends to
// Hub. Hub resolves each tag, as the mirror's may be old.
const hubHosts = `server = "https://registry-1.docker.io"

[host."https://mirror.gcr.io"]
  capabilities = ["pull", "referrers"]
`

// resetZram drops the swap that a runner may boot with on /dev/zram0, which no unit owns (#2390).
// ws's own start fails on a device that holds a size. udev holds the device open for a moment after
// the swapoff, and the kernel then refuses the reset.
func resetZram(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	const reset = "/sys/block/zram0/reset"
	if _, err := os.Stat(reset); errors.Is(err, os.ErrNotExist) {
		return
	}
	swaps, err := os.ReadFile("/proc/swaps")
	e2e.Fatal(t, err)
	if regexp.MustCompile(`(?m)^/dev/zram0\s`).Match(swaps) {
		e2e.Fatal(t, loud(ctx, e2e.Bound, "swapoff", "/dev/zram0"))
	}
	e2e.Fatal(t, e2e.Poll(ctx, 5*time.Second, 100*time.Millisecond, func(context.Context) error {
		return os.WriteFile(reset, []byte("1"), 0o200)
	}))
}

// rootKey lets root log in by a key made here, as on the installer's host, and returns its line. The
// host's WS_KEYS holds that line alone, so that no run gives the maintainer's keys the runner.
func rootKey(t *testing.T) string {
	t.Helper()
	ctx := t.Context()
	key := filepath.Join(t.TempDir(), "key")
	e2e.Fatal(t, e2e.Run(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "ci", "-f", key).Exits(0))
	e2e.Fatal(t, e2e.Run(ctx, "install", "-d", "-m", "700", "/root/.ssh").Exits(0))
	e2e.Fatal(t, e2e.Run(ctx, "install", "-m", "600", key+".pub", rootKeysFile).Exits(0))
	line, err := os.ReadFile(key + ".pub") //nolint:gosec // the key made above
	e2e.Fatal(t, err)
	return strings.TrimSpace(string(line))
}

// poolDevice makes Incus's pool a sparse file on a loop device, as the runner has no spare
// partition, and gives the device. Main's quarter of it comes to about 24 GiB, and the rest holds
// the snapshot of main that its Docker case takes.
func poolDevice(t *testing.T) string {
	t.Helper()
	ctx := t.Context()
	e2e.Fatal(t, e2e.Run(ctx, "truncate", "-s", "96G", "/mnt/ws-pool.img").Exits(0))
	loop, err := text(ctx, "losetup", "--find", "--show", "/mnt/ws-pool.img")
	e2e.Fatal(t, err)
	return loop
}

// hostValues are the host's values. The default guests, main and review, take their default sizes
// and addresses, and -main-alone drops review. WS_FORKS's bounds differ from their defaults, so that a default cannot pass for a
// value read. Let's Encrypt's staging signs Caddy's certificate, as its limits stand each run.
var hostValues = []string{
	"---",
	"WS_SWAP_SIZE_MIB: 64",
	"WS_SLOT: 2",
	"WS_KEYS: [{name: ci, key: %KEY%}]",
	"WS_INCUS_POOL_SOURCE: %LOOP%",
	"WS_SIGNOZ_STORAGE_CAP_GIB: 2",
	"WS_FORKS: {running: 4, total: 16, depth: 2, idle: 30m, keep: 1d}",
	"WS_FORKS_SEMAPHORES: {ci1: 1}",
	// The notifier's cases' stand-in for Telegram's Bot API, on the runner's loopback.
	"WS_NOTIFY_API: http://127.0.0.1:18080",
	// The runner's root holds its image's tools beside the job's, so its floor of free space is 5%.
	"WS_DISKS_ROOT_FREE_PERCENT: 5",
	"WS_ACME_DIRECTORY: https://acme-staging-v02.api.letsencrypt.org/directory",
}

// writeValues writes the host's values, on the pool's device and with root's key, and main's own
// file. The switch keeps ws's night upgrade off the job, on the runner and in each guest, which
// takes the host's. With -main-alone, the values list main alone, which takes its default sizes still.
func writeValues(t *testing.T, loop, key string) {
	t.Helper()
	ctx := t.Context()
	e2e.Fatal(t, e2e.Run(ctx, "install", "-d", "-m", "755", "/etc/ws").Exits(0))
	e2e.Fatal(t, e2e.Run(ctx, "install", "-d", "-m", "700", "/etc/ws/guests/main").Exits(0))
	lines := append(slices.Clone(hostValues), "WS_NIGHTLY_UPGRADES_ENABLED: false")
	if *mainAlone {
		lines = append(lines, "WS_INCUS_GUESTS: [{name: main}]")
	}
	values := strings.NewReplacer("%LOOP%", loop, "%KEY%", key).Replace(strings.Join(lines, "\n") + "\n")
	// main's file names the default locale, so that its copy joins a file with the host's keys.
	// review holds none, so it takes WS_REVIEW by default.
	for file, body := range map[string]string{valuesFile: values, "/etc/ws/guests/main/values.yml": "---\nWS_LOCALE: en_US.UTF-8\n"} {
		install := e2e.Cmd{Args: []string{"install", "-m", "600", "/dev/stdin", file}, Stdin: strings.NewReader(body)}
		e2e.Fatal(t, install.Run(ctx).Exits(0))
	}
}

// aptUnits are apt's daily timers, which the image keeps off and ws masks, its services, and ws's own
// timer, which starts them at night.
var aptUnits = []string{"apt-daily.timer", "apt-daily-upgrade.timer", "apt-daily.service", "apt-daily-upgrade.service",
	"ws-upgrade.timer"}

// aptState prints what starts an upgrade: the uptime, apt's stamps, and the timers and services.
func aptState(ctx context.Context) error {
	uptime, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return err
	}
	fmt.Print("uptime: " + strings.Fields(string(uptime))[0] + " s\n")
	_ = loud(ctx, e2e.Bound, "ls", "-l", "--time-style=+%FT%T", "/var/lib/apt/periodic")
	return loud(ctx, e2e.Bound, append([]string{"systemctl", "show", "-p", "Id,LastTriggerUSec,NextElapseUSecRealtime",
		"-p", "InactiveExitTimestamp,InactiveEnterTimestamp"}, aptUnits...)...)
}
