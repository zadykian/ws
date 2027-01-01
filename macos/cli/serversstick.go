package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/iso"
)

// stickFlags are servers stick's flags: the disk to erase, or a volume erased already.
type stickFlags struct{ disk, volume string }

func newStickCmd(p enginecli.Env, server *string) *cobra.Command {
	var f stickFlags
	c := &cobra.Command{
		Use:   "stick",
		Short: "make the USB stick that installs a bare-metal server",
		Long: "It erases the Mac's one external USB disk, once you say yes, and copies the files of the Ubuntu Server ISO " +
			"that ws pins there. It reads each back, and keeps the ISO in ~/Library/Caches/ws for a later stick. Then " +
			"ws macos servers add writes a server's answers beside the files.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return runStick(c, p, *server, f)
		},
	}
	c.Flags().StringVar(&f.disk, "disk", "", "the external USB disk to erase, as disk4, where the Mac has several")
	c.Flags().StringVar(&f.volume, "volume", "", "a mounted volume, FAT and labelled CIDATA, that takes the files with "+
		"no erase")
	return c
}

// runStick makes the installer's stick. Nothing is erased before the ISO is at hand and known to fit.
func runStick(c *cobra.Command, p enginecli.Env, server string, f stickFlags) error {
	if err := stickRefusal(p, server, f); err != nil {
		return err
	}
	// An end by a signal takes the unfinished download away too.
	ctx, stop := enginecli.UntilSignal(c.Context())
	defer stop()
	m := p.Machine
	var (
		d    disk
		v    volume
		err  error
		on   = f.volume
		room int64
	)
	if on != "" {
		v, err = cidata(ctx, m, on)
		room = v.size
	} else {
		if d, err = pickDisk(ctx, m, f.disk); err == nil {
			err = confirmErase(ctx, c, p, d)
		}
		on, room = d.id, d.size
	}
	if err != nil {
		return err
	}
	image, err := fetchISO(ctx, c, p)
	if err != nil {
		return err
	}
	files, err := filesOf(ctx, m, "@"+image)
	if err != nil {
		return fmt.Errorf("cannot list the files of %s: %w", image, err)
	}
	if need := files.need(); room < need {
		return fmt.Errorf("%s has %s, and the installer needs %s, so nothing is written: take a larger stick", on,
			gigabytes(room), gigabytes(need))
	}
	if f.volume == "" {
		if v, err = eraseDisk(ctx, m, d); err != nil {
			return err
		}
	}
	if v, err = copyFiles(ctx, c, m, image, files, v); err != nil {
		return err
	}
	_, err = fmt.Fprintf(c.OutOrStdout(), "%s holds the installer, and each file reads back as the ISO's: run ws macos "+
		"servers add NAME --target metal --volume %s --address PUBLIC --port PORT\n", v.mount, shellWord(v.mount))
	return err
}

// stickRefusal refuses the user and the flags, before ws reads a disk.
func stickRefusal(p enginecli.Env, server string, f stickFlags) error {
	switch {
	case p.Euid == 0:
		return errors.New("run it as yourself, not root")
	case server != "":
		return errors.New("servers stick takes no --server: one stick installs any server")
	case f.disk != "" && f.volume != "":
		return errors.New("--disk is erased and --volume is not: pass one of them")
	case f.disk != "" && !diskID.MatchString(f.disk):
		return fmt.Errorf("--disk %s is not a whole disk's name, as disk4", f.disk)
	}
	return nil
}

// fetchISO returns the path of the pinned ISO in the user's cache. It fetches the ISO where the
// cache holds none, or one of another SHA-256. Only a missing file sends it on to Ubuntu's archive.
func fetchISO(ctx context.Context, c *cobra.Command, p enginecli.Env) (string, error) {
	m, image := p.Machine, iso.Pinned()
	file := path.Join(p.Getenv("HOME"), "Library/Caches/ws", image.Name)
	_, err := m.Stat(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if err == nil {
		out, err := m.Run(ctx, "shasum", "-a", "256", file)
		if err != nil {
			return "", fmt.Errorf("cannot check %s: %w", file, err)
		}
		if sum, _, _ := strings.Cut(string(out), " "); sum == image.SHA256 {
			return file, nil
		}
	}
	if _, err := m.Run(ctx, "mkdir", "-p", path.Dir(file)); err != nil {
		return "", fmt.Errorf("cannot make %s: %w", path.Dir(file), err)
	}
	for _, url := range []string{image.URL(), image.OldURL()} {
		if err := say(c, "fetching %s, which takes minutes", url); err != nil {
			return "", err
		}
		err := m.Download(ctx, url, file, image.SHA256, effect.Attrs{UID: -1, GID: -1, Mode: 0o644})
		if err == nil {
			return file, nil
		}
		if !errors.Is(err, effect.ErrNotFound) {
			return "", fmt.Errorf("cannot fetch the installer: %w: run it again", err)
		}
	}
	return "", fmt.Errorf("neither %s nor %s has the installer: run ws update for a newer ISO", image.URL(), image.OldURL())
}

// copyFiles copies the ISO's files to the volume but its symlinks, and reads them back. macOS would
// write a symlink to FAT as a file of its own, which Linux reads as text. It returns the volume
// where macOS mounts it anew.
func copyFiles(ctx context.Context, c *cobra.Command, m effect.Machine, image string, files installerFiles,
	v volume) (volume, error) {
	if err := say(c, "copying the installer to %s and reading it back, which takes minutes on a slow stick", v.mount); err != nil {
		return volume{}, err
	}
	if _, err := m.Run(ctx, bsdtar, append([]string{"-x", "-f", image, "-C", v.mount}, files.excludes()...)...); err != nil {
		return volume{}, fmt.Errorf("cannot copy the installer to %s: %w: run it again without --volume, "+
			"which erases the stick, or take another stick", v.mount, err)
	}
	v, err := remount(ctx, m, v)
	if err != nil {
		return volume{}, err
	}
	stick, err := filesOf(ctx, m, append([]string{"-C", v.mount}, files.tops()...)...)
	if err == nil {
		err = files.lack(stick)
	}
	if err != nil {
		return volume{}, fmt.Errorf("the installer on %s is not whole: %w: run it again, or take another stick", v.mount, err)
	}
	if err := files.refuseLinks(m, v.mount); err != nil {
		return volume{}, err
	}
	return v, nil
}

// remount unmounts the volume and mounts it again, so that the read back comes from the stick and
// not from the system's cache. macOS's own readers may hold a volume for a moment after a copy.
func remount(ctx context.Context, m effect.Machine, v volume) (volume, error) {
	const tries, wait = 5, 3 * time.Second
	for try := 1; ; try++ {
		_, err := m.Run(ctx, "diskutil", "unmount", v.id)
		if err == nil {
			break
		}
		if try == tries {
			return volume{}, fmt.Errorf("cannot unmount %s to read it back: %w: close what uses it, then run it again "+
				"with --volume %s", v.mount, err, shellWord(v.mount))
		}
		select {
		case <-ctx.Done():
			return volume{}, ctx.Err()
		case <-time.After(wait):
		}
	}
	if _, err := m.Run(ctx, "diskutil", "mount", v.id); err != nil {
		return volume{}, fmt.Errorf("cannot mount %s again: %w: plug the stick in again, then run it with --volume", v.id, err)
	}
	return mounted(ctx, m, v.id)
}

// mounted returns the CIDATA volume of the partition id, which must be mounted.
func mounted(ctx context.Context, m effect.Machine, id string) (volume, error) {
	v, _, err := cidataVolume(ctx, m, id)
	if err != nil {
		return volume{}, err
	}
	if v.mount == "" {
		return volume{}, fmt.Errorf("macOS mounts no volume of %s: plug the stick in again, then run it with --volume", id)
	}
	return v, nil
}

// say prints a line on stderr, so that a step of minutes is not silent.
func say(c *cobra.Command, format string, a ...any) error {
	_, err := fmt.Fprintf(c.ErrOrStderr(), format+"\n", a...)
	return err
}

// gigabytes prints a size as the stick's label does, by powers of ten.
func gigabytes(n int64) string { return fmt.Sprintf("%.1f GB", float64(n)/1e9) }

// shellWord returns s as a shell reads it: a second volume of one name mounts at "CIDATA 1".
func shellWord(s string) string {
	if strings.ContainsAny(s, " '") {
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	return s
}
