// Command failure prints what a failed host job leaves to read, a group a command: the host's
// swap and failed units, and its guest main. Each guest's plan, upgrade, failed units and sshd
// follow. Root runs it on the runner. It exits 0 past a failed command, as a guest may not exist.
//
//	sudo failure
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// bound is how long one command may run, so that a guest that hangs costs its command alone.
const bound = 2 * time.Minute

// kept is how many of a command's last lines print.
const kept = 400

// failedUnits prints the status of each failed unit, with the last lines of its journal.
const failedUnits = `for unit in $(systemctl --failed --no-legend --plain | cut -d " " -f 1); do
    systemctl status --no-pager --full -n 40 "$unit"
done`

func main() {
	ctx := context.Background()
	show := func(args ...string) { run(ctx, os.Stdout, args...) }
	// A reset of zram0 that the kernel refuses is read here: the swap on it, its size and its units.
	// Their journal follows, as a status ends at ten lines, short of the generator's own error and
	// of what started the setup unit again. The notifier's instances are what a failed unit starts.
	show("cat", "/proc/swaps")
	show("cat", "/sys/block/zram0/disksize")
	show("systemctl", "status", "--no-pager", "--full", "systemd-zram-setup@zram0.service", "dev-zram0.swap")
	show("journalctl", "--no-pager", "-o", "short-precise", "-n", "120", "-u", "systemd-zram-setup@zram0.service",
		"-u", "dev-zram0.swap", "-u", "ws-notify@*")
	// Each failed unit of the host says why it failed, as the doctor's check failed names it alone.
	show("systemctl", "--failed", "--no-pager")
	show("sh", "-c", failedUnits)
	// The shares of root and the pool beside their floors, as the doctor's check disks-space reads them.
	show("/usr/local/bin/ws", "ubuntu", "host", "disks", "space")
	show("df", "-h", "/")
	show("incus", "list")
	show("incus", "config", "show", "main", "--expanded")
	show("incus", "exec", "main", "--", "cloud-init", "status", "--long")
	show("incus", "exec", "main", "--", "tail", "-n", "80", "/var/log/cloud-init-output.log")
	show("incus", "exec", "main", "--", "ip", "-brief", "address")
	show("incus", "exec", "main", "--", "ip", "route")
	show("incus", "exec", "main", "--", "resolvectl", "status")
	show("incus", "exec", "main", "--", "resolvectl", "query", "github.com")
	show("incus", "exec", "main", "--", "curl", "-sS", "-m", "10", "-o", "/dev/null", "-w", `%{http_code}\n`,
		"https://github.com")
	show("incus", "network", "show", "incusbr0")
	show("incus", "network", "acl", "show", "ws-egress")
	show("incus", "network", "acl", "show", "ws-ingress")
	show("nft", "list", "ruleset")
	show("ufw", "status", "verbose")
	show("journalctl", "-n", "60", "--no-pager", "-u", "incus.service")
	show("journalctl", "-n", "60", "--no-pager", "-u", "caddy.service")
	// Each socket that listens, with its process: a unit whose start finds its port held names
	// the port alone.
	show("ss", "-Hlntup")
	for _, guest := range among(listed(ctx), "main", "review") {
		// The host holds the guest due where the guest's plan does, and prints none of it.
		show("incus", "exec", guest, "--", "sh", "-c",
			`/usr/local/bin/ws ubuntu guest setup --plan --in-place 2>&1 | grep -v "^unchanged "`)
		// An upgrade amid the job leaves the guest due only while it runs. So the clock, the timer,
		// the units' journal and apt's history show whether one ran.
		show("incus", "exec", guest, "--", "sh", "-c", "date; systemctl list-timers --all --no-pager ws-upgrade.timer")
		show("incus", "exec", guest, "--", "journalctl", "--no-pager", "-o", "short-precise", "-n", "120",
			"-u", "ws-upgrade.service", "-u", "apt-daily.service", "-u", "apt-daily-upgrade.service")
		show("incus", "exec", guest, "--", "grep", "-E", "^(Start-Date|Install|Upgrade|Remove|End-Date):",
			"/var/log/apt/history.log")
		// systemd's own lines name each unit that needrestart stopped and started, and when.
		show("incus", "exec", guest, "--", "journalctl", "--no-pager", "-o", "short-precise", "-n", "300", "_PID=1")
		// Each failed unit of a guest says why it failed, as the doctor's check guests names it alone.
		show("incus", "exec", guest, "--", "systemctl", "--failed", "--no-pager")
		show("incus", "exec", guest, "--", "sh", "-c", failedUnits)
		// sshd's starts and reloads, as a setup that fails at ssh.service may leave no unit failed.
		show("incus", "exec", guest, "--", "journalctl", "--no-pager", "-o", "short-precise", "-n", "120",
			"-u", "ssh.service", "-u", "ssh.socket")
	}
}

// listed gives Incus's list of the host's instances, a name a line, or nothing where it fails.
func listed(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "incus", "list", "--format", "csv", "--columns", "n").Output()
	return string(out)
}

// among gives those of names that the list holds, as a host of main alone holds no review.
func among(list string, names ...string) []string {
	lines := strings.Fields(list)
	return slices.DeleteFunc(names, func(name string) bool { return !slices.Contains(lines, name) })
}

// run writes the last lines of the command's output, its stdout and stderr joined, to w in a group
// of the command's own line. A command that does not start or runs out of its bound says so there.
func run(ctx context.Context, w io.Writer, args ...string) {
	ctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...) //nolint:gosec // the step's own commands
	cmd.WaitDelay = 10 * time.Second
	out, err := cmd.CombinedOutput()
	text := string(out)
	if err != nil && cmd.ProcessState == nil {
		text += err.Error() + "\n"
	} else if ctx.Err() != nil {
		text += fmt.Sprintf("stopped at its bound of %s\n", bound)
	}
	printGroup(w, strings.Join(args, " "), text)
}

// printGroup writes text's last lines under name, in a group of Actions.
func printGroup(w io.Writer, name, text string) {
	_, _ = fmt.Fprintf(w, "::group::%s\n%s::endgroup::\n", name, tail(text, kept))
}

// tail gives text's last n lines, each with its newline.
func tail(text string, n int) string {
	if text == "" {
		return ""
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	lines := strings.SplitAfter(text, "\n")
	lines = lines[:len(lines)-1]
	return strings.Join(lines[max(0, len(lines)-n):], "")
}
