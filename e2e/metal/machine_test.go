package metal

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// answersUUID is the ext4 volume that the ISO mounts on /subiquity_config, whose answers.yaml its
// screens read.
const answersUUID = "00c629d6-06ab-4dfd-b21e-c3186f34105d"

// screens answers the two screens that ws's answers leave to a person, as the runbook takes them.
// The drives are listed from the largest, so index 0 is the machine's disk.
const screens = `Network:
  accept-default: true
Filesystem:
  guided: true
  guided-index: 0
  guided-method: lvm
InstallProgress:
  reboot: true
Serial:
  rich: false
`

// machine is the made-up server in QEMU: a disk, the firmware's variables and a TPM, whose state is
// files in dir, so each outlives a run of QEMU.
type machine struct {
	dir, iso, seed string
	// ssh is the ssh command that logs in to the installed host as root.
	ssh []string
	// end is when the cases stop, so that a failure still has the time to print.
	end time.Time
	// runs is each run of QEMU, the last one's the machine's now.
	runs []*vm
}

// vm is a run of QEMU and its TPM's.
type vm struct {
	qemu, tpm    *process
	serial, hvc0 *console
}

// process is a program in the background, whose output goes to a file.
type process struct {
	cmd  *exec.Cmd
	log  string
	done chan struct{}
}

// launch starts the program, with its output in the file log.
func launch(log string, args ...string) (*process, error) {
	file, err := os.OpenFile(log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) //nolint:gosec // the machine's own directory
	if err != nil {
		return nil, err
	}
	p := &process{cmd: exec.Command(args[0], args[1:]...), log: log, done: make(chan struct{})} //nolint:gosec // the machine's own programs
	p.cmd.Stdout, p.cmd.Stderr = file, file
	if err := p.cmd.Start(); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	go func() {
		defer close(p.done)
		_ = p.cmd.Wait() // ended reads how it ended from its state
		_ = file.Close()
	}()
	return p, nil
}

// ended says whether the program ended. Its error says how, where that is no exit 0.
func (p *process) ended() (bool, error) {
	select {
	case <-p.done:
	default:
		return false, nil
	}
	if p.cmd.ProcessState.Success() {
		return true, nil
	}
	text, _ := os.ReadFile(p.log)
	return true, fmt.Errorf("%s ended by %s:\n%s", filepath.Base(p.cmd.Path), p.cmd.ProcessState, last(string(text), 20))
}

// stop ends the program, and kills it where it takes over 10 seconds.
func (p *process) stop() {
	_ = p.cmd.Process.Signal(syscall.SIGTERM) // it may have ended by itself
	select {
	case <-p.done:
	case <-time.After(10 * time.Second):
		_ = p.cmd.Process.Kill()
		<-p.done
	}
}

// path gives the machine's file of the name.
func (m *machine) path(name string) string { return filepath.Join(m.dir, name) }

// now is the machine's run of QEMU.
func (m *machine) now() *vm { return m.runs[len(m.runs)-1] }

// create writes the machine's files: its blank disk, the firmware's variables with Microsoft's keys
// enrolled, and the two volumes of the answers.
func (m *machine) create(ctx context.Context) error {
	if err := os.MkdirAll(m.path("tpm"), 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(m.path("screens"), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(m.path("screens/answers.yaml"), []byte(screens), 0o600); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"truncate", "-s", "500G", m.path("disk")},
		{"cp", "/usr/share/OVMF/OVMF_VARS_4M.ms.fd", m.path("vars")},
		{"mkfs.vfat", "-n", "CIDATA", "-C", m.path("cidata"), "8192"},
		{"mcopy", "-i", m.path("cidata"), filepath.Join(m.seed, "user-data"), filepath.Join(m.seed, "meta-data"), "::"},
		{"mkfs.ext4", "-q", "-U", answersUUID, "-d", m.path("screens"), m.path("answers"), "16M"},
	} {
		if err := e2e.Run(ctx, args...).Exits(0); err != nil {
			return err
		}
	}
	return nil
}

// start runs the machine. With the installer, it boots the ISO beside the answers' volumes, and QEMU
// ends as the installer reboots. Without it, it boots its disk, with the console hvc0.
func (m *machine) start(ctx context.Context, installer bool) error {
	sockets, err := os.MkdirTemp(m.dir, "run-") // one for each run, as a console's socket must be QEMU's
	if err != nil {
		return err
	}
	tpm, serial, hvc0 := filepath.Join(sockets, "tpm"), filepath.Join(sockets, "serial"), filepath.Join(sockets, "hvc0")
	v := &vm{}
	// AppArmor keeps swtpm to its package's own directories, so it runs unconfined.
	if v.tpm, err = launch(m.path("swtpm.log"), "aa-exec", "-p", "unconfined", "--", "swtpm", "socket", "--tpm2",
		"--tpmstate", "dir="+m.path("tpm"), "--ctrl", "type=unixio,path="+tpm); err != nil {
		return err
	}
	m.runs = append(m.runs, v)
	if err := e2e.Poll(ctx, e2e.Bound, keyGap, func(context.Context) error {
		_, err := os.Stat(tpm)
		return err
	}); err != nil {
		_, ended := v.tpm.ended()
		return errors.Join(err, ended)
	}
	args := []string{
		"qemu-system-x86_64", "-name", "metal", "-nodefaults", "-display", "none", "-vga", "std",
		"-machine", "q35,smm=on,accel=kvm", "-cpu", "host", "-smp", "4", "-m", "12G",
		"-global", "driver=cfi.pflash01,property=secure,value=on",
		"-drive", "if=pflash,format=raw,unit=0,readonly=on,file=/usr/share/OVMF/OVMF_CODE_4M.ms.fd",
		"-drive", "if=pflash,format=raw,unit=1,file=" + m.path("vars"),
		"-chardev", "socket,id=tpm,path=" + tpm, "-tpmdev", "emulator,id=tpm0,chardev=tpm", "-device", "tpm-tis,tpmdev=tpm0",
		"-drive", "if=none,id=disk,format=raw,cache=unsafe,discard=unmap,file=" + m.path("disk"),
		"-device", "virtio-blk-pci,drive=disk,serial=disk",
		"-device", "virtio-rng-pci",
		// No ROM, as the firmware never boots by the network.
		"-netdev", "user,id=net,ipv6=off,hostfwd=tcp:127.0.0.1:" + sshPort + "-:22",
		"-device", "virtio-net-pci,netdev=net,romfile=",
		"-chardev", "socket,id=serial,server=on,wait=off,path=" + serial, "-serial", "chardev:serial",
	}
	if installer {
		args = append(args, "-no-reboot",
			"-drive", "if=none,id=iso,media=cdrom,readonly=on,format=raw,file="+m.iso, "-device", "ide-cd,drive=iso,bootindex=0",
			"-drive", "if=none,id=cidata,readonly=on,format=raw,file="+m.path("cidata"), "-device", "virtio-blk-pci,drive=cidata",
			"-drive", "if=none,id=answers,readonly=on,format=raw,file="+m.path("answers"), "-device", "virtio-blk-pci,drive=answers")
	} else {
		args = append(args, "-chardev", "socket,id=hvc0,server=on,wait=off,path="+hvc0,
			"-device", "virtio-serial-pci", "-device", "virtconsole,chardev=hvc0")
	}
	if v.qemu, err = launch(m.path("qemu.log"), args...); err != nil {
		return err
	}
	v.serial, err = dial(ctx, "ttyS0", serial)
	if err == nil && !installer {
		v.hvc0, err = dial(ctx, "hvc0", hvc0)
	}
	if err != nil {
		_, ended := v.qemu.ended()
		return errors.Join(err, ended)
	}
	return nil
}

// stop ends the machine's run, where one goes on.
func (m *machine) stop() {
	if len(m.runs) == 0 {
		return
	}
	for _, p := range []*process{m.now().qemu, m.now().tpm} {
		if p != nil {
			p.stop()
		}
	}
}

// wait polls the probe, for the bound at most and never past the cases' end. It fails at once where
// QEMU ended, as no probe of a dead machine passes.
func (m *machine) wait(ctx context.Context, bound, step time.Duration, probe func(context.Context) error) error {
	var dead error
	err := e2e.Poll(ctx, m.left(bound), step, func(ctx context.Context) error {
		if ended, err := m.now().qemu.ended(); ended {
			dead = errors.Join(errors.New("QEMU ended under the case"), err)
			return nil
		}
		return probe(ctx)
	})
	return errors.Join(err, dead)
}

// left cuts the bound at the cases' end.
func (m *machine) left(bound time.Duration) time.Duration {
	return max(min(bound, time.Until(m.end)), time.Second)
}

// on runs the shell script as root of the installed host, by ssh.
func (m *machine) on(ctx context.Context, bound time.Duration, script string) e2e.Result {
	quoted := "'" + strings.ReplaceAll(script, "'", `'\''`) + "'"
	return e2e.Cmd{Args: append(m.ssh[:len(m.ssh):len(m.ssh)], "sh -ec "+quoted), Bound: bound}.Run(ctx)
}
