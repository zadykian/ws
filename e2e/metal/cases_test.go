// Package metal holds the e2e test that installs a host as a real one is. Ubuntu's own installer
// boots in QEMU from the one FAT stick that holds ws's answers too, and the line of ws macos servers
// enroll sets the host up. It needs root, /dev/kvm and the programs that e2e.yml's job metal installs.
package metal

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// sshPort is the loopback port that leads to the machine's sshd.
	sshPort = "2222"
	// installBound bounds the installer, and setupBound the first setup, which takes 8 to 13.5 minutes on a
	// runner itself.
	installBound = 40 * time.Minute
	setupBound   = 40 * time.Minute
	// bootBound bounds a boot until a login, and readBound a read of ws's that asks each guest.
	bootBound = 6 * time.Minute
	readBound = 5 * time.Minute
	// failureBound is the time that a failure keeps to print what the machine holds.
	failureBound = 5 * time.Minute
)

var (
	iso  = flag.String("iso", "", "the installer's ISO")
	seed = flag.String("seed", "", "the directory that e2e/install/answers wrote")
	key  = flag.String("key", "", "the private key whose public half the answers hold")
	tag  = flag.String("release", "", "the release's tag that the answers install")
	work = flag.String("work", "", "the directory of the machine's files, with 60 GiB free")
)

// TestCases installs a host by the real installer, sets it up as enroll does, and reboots it.
//
//nolint:paralleltest // the cases follow one machine
func TestCases(t *testing.T) {
	e2e.Gate(t)
	for _, value := range []*string{iso, seed, key, tag, work} {
		if *value == "" {
			e2e.Fatal(t, errors.New("-iso, -seed, -key, -release and -work each need a value"))
		}
	}
	password, err := os.ReadFile(filepath.Join(*seed, "password"))
	e2e.Fatal(t, err)
	e2e.Mask(string(password))
	dir, err := os.MkdirTemp(*work, "metal-")
	e2e.Fatal(t, err)
	limit, set := t.Deadline()
	if !set {
		limit = time.Now().Add(2 * time.Hour)
	}
	m := &machine{dir: dir, iso: *iso, seed: *seed, end: limit.Add(-failureBound - time.Minute), ssh: []string{
		"ssh", "-T", "-F", "/dev/null", "-i", *key, "-p", sshPort, "-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes",
		"-o", "StrictHostKeyChecking=accept-new", "-o", "UserKnownHostsFile=" + filepath.Join(dir, "known_hosts"),
		"-o", "ConnectTimeout=10", "-o", "ServerAliveInterval=15", "-o", "LogLevel=ERROR", "root@127.0.0.1",
	}}
	t.Cleanup(func() {
		m.stop()
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	e2e.Cleanup(t, failureBound, func(ctx context.Context) {
		if t.Failed() {
			m.failure(ctx, string(password))
		}
	})

	e2e.Must(t, "the machine's disk, the installer's FAT stick and the screens' answers are made", m.create)
	e2e.Must(t, "the stick's shim and GRUB boot the installer with Secure Boot on", m.bootInstaller)
	e2e.Must(t, "the installer answers its two screens, installs and reboots", m.installs)
	e2e.Must(t, "the installed host boots from its disk and takes ssh by the answers' key", m.bootHost)
	e2e.Must(t, "enroll's wait finds the first boot ended and ws there", m.enrolls(bootBound, firstBootLine))
	e2e.Must(t, "the host pulls Docker Hub's images by Google's mirror", m.pullsByMirror)
	e2e.Must(t, "enroll's first setup passes over one login", m.enrolls(setupBound, firstRunLine))
	e2e.Check(t, "the host runs the answers' release", m.prints(*tag, "ws version"))
	e2e.Check(t, "root is 124 GiB, its ext4 grown to it", m.prints("133143986176 grown", rootSize))
	e2e.Check(t, "ws-pool holds the rest of the group, and the pool ws it", m.prints("0 ONLINE whole", poolSize))
	e2e.Check(t, "the one swap is zram, as large as the RAM, and the installer's file is gone",
		m.prints("/dev/zram0 whole gone", swap))
	e2e.Check(t, "Secure Boot is on", m.prints("1",
		"od -An -tu1 -j4 -N1 /sys/firmware/efi/efivars/SecureBoot-8be4df61-93ca-11d2-aa0d-00e098032b8c | tr -d ' '"))
	e2e.Check(t, "each key opens, sealed by the host's key and the TPM's",
		m.prints(strings.TrimSpace(strings.Repeat(hostAndTPM+"\n", 3)), sealedKeys))
	e2e.Must(t, "the guests' ssh agent stops", m.does("systemctl stop "+agent))
	e2e.Check(t, "the agent signs main's request that starts it", m.mainSignsFrom("inactive"))
	e2e.Must(t, "the host comes back from a reboot", m.reboots)
	e2e.Check(t, "no stop timed out in the first boot, its reboot included", m.lateStops)
	e2e.Check(t, "the agent runs after the reboot, and signs main's first request", m.mainSignsFrom("active"))
	e2e.Check(t, "ws ubuntu host setup --plan leaves nothing to do", func(ctx context.Context) error {
		return planLeft(m.on(ctx, m.left(readBound), "ws ubuntu host setup --plan"))
	})
	e2e.Check(t, "the doctor passes", func(ctx context.Context) error {
		return m.wait(ctx, 2*readBound, 15*time.Second, m.doctor(time.Now()))
	})
	// The last, as a login that hits its bound ends the test.
	e2e.Check(t, "root's password logs in on the console", func(ctx context.Context) error {
		return m.consoleLogin(ctx, string(password))
	})
}

// doctor runs the doctor once. A run whose report is new prints it with failedUnits, as the doctor
// drops a check's output. A wait that passes late thus still names what it waited for.
func (m *machine) doctor(began time.Time) func(context.Context) error {
	var last string
	return func(ctx context.Context) error {
		r := m.on(ctx, m.left(readBound), "ws ubuntu host doctor")
		err := r.Exits(0)
		since := time.Since(began).Round(time.Second)
		switch {
		case err == nil:
		case r.Stdout == last:
			fmt.Printf("the doctor failed %s into its case, with the report above\n", since)
		default:
			last = r.Stdout
			units := m.on(ctx, m.left(e2e.Bound), failedUnits)
			fmt.Printf("the doctor failed %s into its case:\n%s%s%s%s\n", since, r.Stdout, r.Stderr, units.Stdout, units.Stderr)
		}
		return err
	}
}

// failedUnits prints the host's uptime, and the last lines of each unit that systemd lists failed.
const failedUnits = `uptime
for unit in $(systemctl list-units --state=failed --no-legend --plain | cut -d ' ' -f 1); do
    echo "== $unit failed, its last lines"
    journalctl -q -b --no-pager -n 20 -u "$unit"
done`

// rootSize prints the size of root's volume in bytes, and whether its ext4 takes all but the 5% that
// ext4 keeps for itself.
const rootSize = `size=$(blockdev --getsize64 "$(findmnt -no SOURCE /)")
fs=$(df -B1 --output=size / | tail -n 1)
[ "$fs" -gt $((size / 100 * 95)) ] && fits=grown || fits="$fs bytes of ext4"
echo "$size $fits"`

// poolSize prints what root's group has free, the health of the pool ws, and whether the pool is
// ws-pool whole, less the 2% that ZFS keeps at most.
const poolSize = `group=$(lvs --noheadings -o vg_name "$(findmnt -no SOURCE /)" | tr -d ' ')
free=$(vgs --noheadings --units b --nosuffix -o vg_free "$group" | tr -d ' ')
size=$(blockdev --getsize64 "/dev/$group/ws-pool")
pool=$(zpool list -Hpo size ws)
[ "$pool" -le "$size" ] && [ "$pool" -gt $((size / 100 * 98)) ] && fits=whole || fits="$pool of $size bytes"
echo "$free $(zpool list -Ho health ws) $fits"`

// swap prints each swap, whether zram's device is within 1 percent of the RAM, and whether the
// installer's swap file is gone. swapon shows a page less than the device.
const swap = `ram=$(($(awk '/^MemTotal:/ { print $2 }' /proc/meminfo) * 1024))
size=$(cat /sys/block/zram0/disksize)
[ "$size" -le $((ram / 100 * 101)) ] && [ "$size" -ge $((ram / 100 * 99)) ] && fits=whole || fits="$size of $ram bytes"
[ -e /swap.img ] && file=left || file=gone
echo $(swapon --show=NAME --noheadings) "$fits" "$file"`

// hostAndTPM is the ID that starts a seal by both keys, as systemd's source defines it.
const hostAndTPM = "93a894094874449090caf2fc93cab553"

// sealedKeys opens the host's key and each guest's by the name in its seal, and prints the ID that
// starts each one's seal.
const sealedKeys = `for key in deploy:host/deploy sign-main:guests/main/sign sign-review:guests/review/sign; do
    cred=/var/lib/ws/keys/${key#*:}.cred
    systemd-creds decrypt --name="${key%%:*}" "$cred" - >/dev/null || exit 1
    base64 -d "$cred" | od -An -tx1 -N16 | tr -d ' '
done`

// planLeft returns nil where the plan changes nothing and prints no warning. Its error holds each line
// but those of what stays unchanged, as the output's tail alone may name no unit that changes.
func planLeft(r e2e.Result) error {
	err := r.Clean(0)
	if err == nil {
		return nil
	}
	var left []string
	for line := range strings.Lines(r.Stdout + "\n" + r.Stderr) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "unchanged ") {
			left = append(left, line)
		}
	}
	return fmt.Errorf("%w\nthe plan less its unchanged lines:\n> %s", err, strings.Join(left, "\n> "))
}

// does is a case whose script passes on the installed host.
func (m *machine) does(script string) func(context.Context) error {
	return func(ctx context.Context) error { return m.on(ctx, m.left(readBound), script).Exits(0) }
}

// prints is a case whose script prints want on the installed host.
func (m *machine) prints(want, script string) func(context.Context) error {
	return func(ctx context.Context) error {
		r := m.on(ctx, m.left(e2e.Bound), script)
		return errors.Join(r.Exits(0), e2e.Equal(r.Text(), want))
	}
}

// failure prints what the machine holds for whoever reads the run: each console's text, and the
// installer's logs, from the live installer or from the installed host.
func (m *machine) failure(ctx context.Context, password string) {
	if len(m.runs) == 0 {
		return
	}
	m.logs(ctx, password)
	for i, v := range m.runs {
		for _, c := range []*console{v.serial, v.hvc0} {
			if c != nil {
				text, _ := c.since(0)
				e2e.Group(fmt.Sprintf("the console %s of QEMU's run %d", c.name, i+1), last(text, logLines))
			}
		}
	}
	for _, name := range []string{"qemu.log", "swtpm.log"} {
		text, err := os.ReadFile(m.path(name))
		if err != nil {
			text = []byte(err.Error())
		}
		e2e.Group(name, last(string(text), logLines))
	}
}

// stickLogs prints what the live installer holds as its medium, and which volume cloud-init took the
// answers from.
const stickLogs = `findmnt /cdrom
cloud-init status --long
grep -h 'data from' /var/log/cloud-init.log`

// installerLogs prints /var/log/installer, less its binary files.
const installerLogs = `ls -lR /var/log/installer
find /var/log/installer -type f \( -name '*.log' -o -name '*.txt' \) -exec tail -v -n 300 {} +`

// hostLogs prints how the first boot and the first setup went, what failed since, and what the
// doctor's checks read, as the doctor drops their output.
const hostLogs = `cat /var/lib/cloud/data/status.json || true
tail -n 400 /var/log/cloud-init-output.log
journalctl --no-pager -n 400 -u ws-first-setup.service
systemctl --no-pager --failed
journalctl --no-pager -b -p warning | tail -n 200
(cd /opt/ws/ubuntu/host && mise bootstrap services status; ws unit active) || true
zpool status -v ws || true
for check in "upgrades check" "tailscale check" "ikeward status" "disks smart" "disks space" "disks snapshots" \
    "caddy certificate" "caddy record" "nvidia check" "fans check" "guests check"; do
    sh -c "ws ubuntu host $check" || true
done
journalctl --no-pager -u 'ws-git-proxy*' -n 50 || true`

// logs prints the machine's own logs. The installer opens a root shell at Ctrl-Z. The installed host
// is asked by ssh, and on its console where ssh does not answer.
func (m *machine) logs(ctx context.Context, password string) {
	v := m.now()
	if v.qemu == nil || v.serial == nil {
		e2e.Group("the machine's logs", "QEMU never started")
		return
	}
	if ended, err := v.qemu.ended(); ended {
		e2e.Group("the machine's logs", fmt.Sprintf("QEMU ended, so they stay on its disk: %v", err))
		return
	}
	scripts := []struct{ name, text string }{{"/var/log/installer", installerLogs}}
	shell := v.hvc0
	if shell == nil {
		scripts = append(scripts, struct{ name, text string }{"the installer's medium and its answers", stickLogs})
		shell = v.serial
		err := shell.send(ctx, "\x1a")
		if err == nil {
			err = shell.answers(ctx, e2e.Bound)
		}
		if err != nil {
			e2e.Group("the installer's shell", err.Error())
			return
		}
	} else {
		scripts = append(scripts, struct{ name, text string }{"the first boot and the doctor's reads", hostLogs})
		if m.on(ctx, e2e.Bound, "true").Exits(0) == nil {
			shell = nil
		} else if err := shell.login(ctx, e2e.Bound, password); err != nil {
			e2e.Group("the console's login", err.Error())
			return
		}
	}
	for _, script := range scripts {
		if shell == nil {
			r := m.on(ctx, 2*e2e.Bound, script.text)
			e2e.Group(script.name, r.Stdout+r.Stderr)
			continue
		}
		text, err := shell.run(ctx, 2*e2e.Bound, script.text)
		if err != nil {
			text += "\n" + err.Error()
		}
		e2e.Group(script.name, text)
	}
}
