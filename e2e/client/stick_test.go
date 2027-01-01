package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// stickAt is where macOS mounts the installer's stick.
const stickAt = "/Volumes/CIDATA"

// TestStick runs the stick job's one case, on a runner that ws macos setup never touched.
//
//nolint:paralleltest // the case erases and mounts a disk of the runner's
func TestStick(t *testing.T) {
	e2e.Gate(t)
	m := &mac{home: homeAtRoot(t)}
	e2e.Script(t, "97-stick", m.stick)
}

// stick makes the installer's stick by ws macos servers stick --volume, from the ISO as Ubuntu
// serves it. The runner has no USB disk, so an image stands for the stick, erased as ws erases one.
func (m *mac) stick(t *testing.T) {
	ctx := t.Context()
	tmp, err := os.MkdirTemp("", "stick")
	e2e.Fatal(t, err)
	cache := m.home + "/Library/Caches/ws"
	pin, err := filepath.Abs("internal/iso/ubuntu.sha256")
	e2e.Fatal(t, err)
	text, err := read(pin)
	e2e.Fatal(t, err)
	f := strings.Fields(text)
	if len(f) != 2 {
		e2e.Fatal(t, fmt.Errorf("the ISO's pin is no line of sha256sum's: %q", text))
	}
	image := cache + "/" + f[1]
	disk := ""
	e2e.Cleanup(t, 2*time.Minute, func(ctx context.Context) {
		if disk != "" {
			e2e.Run(ctx, "hdiutil", "detach", "-force", disk)
		}
		_ = os.Remove(image)
		// The ISO's directories unpack with no write bit.
		e2e.Run(ctx, "chmod", "-R", "u+w", tmp)
		_ = os.RemoveAll(tmp)
	})

	e2e.Fatal(t, e2e.Run(ctx, "hdiutil", "create", "-quiet", "-size", "4g", "-type", "SPARSE", tmp+"/stick").Exits(0))
	attach := e2e.Run(ctx, "hdiutil", "attach", "-nomount", tmp+"/stick.sparseimage")
	e2e.Fatal(t, attach.Exits(0))
	devices := strings.Fields(attach.Text())
	if len(devices) == 0 {
		e2e.Fatal(t, errors.New("hdiutil named no disk of the image"))
	}
	disk = strings.TrimPrefix(devices[0], "/dev/")
	e2e.Fatal(t, stickErased(ctx, disk))

	// Each refusal leaves the volume and what it holds.
	e2e.Fatal(t, os.WriteFile(stickAt+"/marker", []byte("kept\n"), 0o600))
	e2e.Error(t, stickRefused(ctx, "the Mac has no external USB disk"))
	e2e.Error(t, stickRefused(ctx, "not an external, physical USB disk", "--disk", "disk0"))
	e2e.Error(t, stickRefused(ctx, "on Disk Image, not an external, physical USB disk", "--disk", disk))

	start := time.Now()
	r := e2e.Cmd{Args: []string{ws, "macos", "servers", "stick", "--volume", stickAt}, Bound: 10 * time.Minute,
		Show: os.Stdout}.Run(ctx)
	t.Logf("ws macos servers stick took %d s", int(time.Since(start).Seconds()))
	e2e.Fatal(t, r.Exits(0))
	if next := "ws macos servers add NAME --target metal --volume " + stickAt + " "; !strings.Contains(r.Stdout, next) {
		e2e.Error(t, fmt.Errorf("servers stick named no next command, %q", next))
	}

	e2e.Fatal(t, e2e.Cmd{Args: []string{"shasum", "-a", "256", "-c", pin}, Bound: 2 * time.Minute, Dir: cache}.Run(ctx).Exits(0))
	e2e.Fatal(t, os.Mkdir(tmp+"/iso", 0o700))
	e2e.Fatal(t, e2e.Cmd{Args: []string{"bsdtar", "-xf", image, "-C", tmp + "/iso"}, Bound: 3 * time.Minute}.Run(ctx).Exits(0))
	n, err := matchTree(stickAt, tmp+"/iso")
	t.Logf("%s holds %d files of the ISO", stickAt, n)
	e2e.Error(t, err)
	if !isFile(stickAt + "/EFI/boot/bootx64.efi") {
		e2e.Error(t, errors.New("the stick lacks /EFI/boot/bootx64.efi, which the firmware boots"))
	}
	if marker, err := read(stickAt + "/marker"); err != nil || marker != "kept\n" {
		e2e.Error(t, fmt.Errorf("the volume's own file is %q, %w; want it kept", marker, err))
	}
	// servers add takes the volume, and stops past it alone, as 23-cidata's does.
	e2e.Error(t, refused(ctx, stickAt, "no release's build", "stdin is no terminal"))
}

// stickErased erases the image's disk by the command that ws erases a stick by. It must leave an MBR
// whose first partition is a FAT32 volume, mounted at stickAt.
func stickErased(ctx context.Context, disk string) error {
	erase := e2e.Cmd{Args: []string{"diskutil", "eraseDisk", "FAT32", "CIDATA", "MBRFormat", disk}, Bound: 2 * time.Minute}
	if err := erase.Run(ctx).Exits(0); err != nil {
		return err
	}
	for _, c := range []struct {
		args  []string
		wants []string
	}{
		{[]string{"diskutil", "list", disk}, []string{"FDisk_partition_scheme"}},
		{[]string{"diskutil", "info", disk + "s1"}, []string{"MS-DOS FAT32", "CIDATA", stickAt}},
	} {
		r := e2e.Run(ctx, c.args...)
		if err := r.Exits(0); err != nil {
			return err
		}
		for _, want := range c.wants {
			if !strings.Contains(r.Stdout, want) {
				return fmt.Errorf("%s shows no %q after the erase:\n%s", strings.Join(c.args, " "), want, r.Stdout)
			}
		}
	}
	return nil
}

// stickRefused holds where servers stick with the flags exits 1 and prints why.
func stickRefused(ctx context.Context, why string, flags ...string) error {
	r := joined(ctx, append([]string{ws, "macos", "servers", "stick"}, flags...)...)
	if err := r.Exits(1); err != nil {
		return err
	}
	if !strings.Contains(r.Stdout, why) {
		return fmt.Errorf("servers stick %s printed no %q:\n%s", strings.Join(flags, " "), why, r.Stdout)
	}
	return nil
}

// matchTree compares each file and directory below tree with that of stick, byte by byte, and counts
// the files. A symlink must be missing from the stick, where macOS writes one as a file that Linux
// reads as text.
func matchTree(stick, tree string) (int, error) {
	n := 0
	err := filepath.WalkDir(tree, func(at string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(tree, at)
		if err != nil {
			return err
		}
		switch copied := filepath.Join(stick, name); {
		case d.IsDir():
			if info, err := os.Stat(copied); err != nil || !info.IsDir() {
				return fmt.Errorf("the stick lacks the ISO's directory %s", name)
			}
		case d.Type().IsRegular():
			n++
			if err := sameBytes(copied, at); err != nil {
				return fmt.Errorf("the ISO's %s: %w", name, err)
			}
		case d.Type()&fs.ModeSymlink != 0:
			if _, err := os.Lstat(copied); err == nil {
				return fmt.Errorf("the stick holds %s, a symlink on the ISO", name)
			} else if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		return nil
	})
	if err == nil && n == 0 {
		err = fmt.Errorf("%s holds no file to compare", tree)
	}
	return n, err
}

// sameBytes holds where the two files hold the same bytes. It reads them in parts, as the
// installer's take hundreds of megabytes.
func sameBytes(got, want string) error {
	a, err := os.Open(got) //nolint:gosec // a case reads the paths it names
	if err != nil {
		return err
	}
	defer func() { _ = a.Close() }()
	b, err := os.Open(want) //nolint:gosec // as above
	if err != nil {
		return err
	}
	defer func() { _ = b.Close() }()
	x, y := make([]byte, 1<<20), make([]byte, 1<<20)
	for {
		n, errA := io.ReadFull(a, x)
		k, errB := io.ReadFull(b, y)
		if !bytes.Equal(x[:n], y[:k]) {
			return fmt.Errorf("%s is not %s", got, want)
		}
		if errA != nil || errB != nil {
			return errors.Join(ended(errA), ended(errB))
		}
	}
}

// ended is the error of a read but for that of a file's end.
func ended(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return nil
	}
	return err
}
