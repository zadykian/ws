package client

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// conf writes ws's server file: a LAN host, at slot 0.
func (m *mac) conf(t *testing.T) {
	ctx := t.Context()
	e2e.Fatal(t, e2e.Run(ctx, "mkdir", "-p", m.home+"/.ssh").Exits(0))
	e2e.Fatal(t, confWrite(ctx, "/etc/ws", "ws", "WS_TARGET: lan\n"))
	// A config of the user's own, which mise bootstrap keeps a copy of as it adds the Include.
	config := m.home + "/.ssh/config"
	if _, err := os.Stat(config); err != nil {
		e2e.Fatal(t, os.WriteFile(config, []byte("Host *\n    ServerAliveInterval 60\n"), 0o600))
	}
}

// server prints ws's values with a second server's file beside ws's, which must pass.
func (m *mac) server(t *testing.T) {
	ctx := t.Context()
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
		e2e.Run(ctx, "sudo", "rm", "-rf", "/etc/ws/servers/lab")
	})
	e2e.Fatal(t, confWrite(ctx, "/etc/ws", "lab", "WS_SLOT: 1\n"))
	if err := joined(ctx, ws, "macos", "values", "print", "--server", "ws").Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("ws macos values print --server ws failed with a second server beside it: %w", err))
	}
}

// cidata runs ws macos servers add on volumes that diskutil reads: a FAT volume labelled CIDATA
// passes. One of another label, a folder inside the volume and the volume's device node are
// refused. The add then stops before any write: this build is no release's, and a release's build
// finds no ~/.ssh/ws-auth.pub before seward's case. So it proves diskutil's keys on macOS.
func (m *mac) cidata(t *testing.T) {
	ctx := t.Context()
	made, err := os.MkdirTemp("", "cidata")
	e2e.Fatal(t, err)
	// The real path, as diskutil names the mount by it, and macOS's temporary directory is under a
	// link.
	tmp, err := filepath.EvalSymlinks(made)
	e2e.Fatal(t, err)
	e2e.Cleanup(t, 2*time.Minute, func(ctx context.Context) {
		mounts, _ := filepath.Glob(tmp + "/mnt-*")
		for _, mount := range mounts {
			e2e.Run(ctx, "hdiutil", "detach", "-force", mount)
		}
		_ = os.RemoveAll(tmp)
	})

	for _, label := range []string{"CIDATA", "OTHER"} {
		e2e.Fatal(t, volume(ctx, tmp, label))
	}
	e2e.Fatal(t, e2e.Run(ctx, "mkdir", tmp+"/mnt-CIDATA/sub").Exits(0))
	e2e.Fatal(t, refused(ctx, tmp+"/mnt-CIDATA", "no release's build", "ws-auth.pub is missing"))
	e2e.Fatal(t, refused(ctx, tmp+"/mnt-OTHER", "is not a FAT volume labelled CIDATA"))
	e2e.Fatal(t, refused(ctx, tmp+"/mnt-CIDATA/sub", "is inside volume CIDATA", "is not a FAT volume labelled CIDATA"))
	// diskutil answers for a device node with the volume's mount point, so the node is refused as
	// inside it, whatever diskutil answers for a folder.
	df := e2e.Run(ctx, "df", tmp+"/mnt-CIDATA")
	e2e.Fatal(t, df.Exits(0))
	lines := strings.Split(df.Text(), "\n")
	if len(lines) < 2 || len(strings.Fields(lines[1])) == 0 {
		e2e.Fatal(t, fmt.Errorf("df names no device of %s/mnt-CIDATA:\n%s", tmp, df.Stdout))
	}
	e2e.Fatal(t, refused(ctx, strings.Fields(lines[1])[0], "is inside volume CIDATA"))
}

// volume attaches a new FAT image labelled label at tmp/mnt-LABEL.
func volume(ctx context.Context, tmp, label string) error {
	for _, args := range [][]string{
		{"hdiutil", "create", "-quiet", "-size", "8m", "-fs", "MS-DOS", "-volname", label, "-o", tmp + "/" + label + ".dmg"},
		{"mkdir", tmp + "/mnt-" + label},
		{"hdiutil", "attach", "-quiet", "-nobrowse", "-mountpoint", tmp + "/mnt-" + label, tmp + "/" + label + ".dmg"},
	} {
		if err := e2e.Run(ctx, args...).Exits(0); err != nil {
			return err
		}
	}
	return nil
}

// refused holds where servers add on the path exits 1, with one of the whys in what it prints.
func refused(ctx context.Context, at string, whys ...string) error {
	r := joined(ctx, ws, "macos", "servers", "add", "lab2", "--volume", at)
	if err := r.Exits(1); err != nil {
		return err
	}
	for _, why := range whys {
		if strings.Contains(r.Stdout, why) {
			return nil
		}
	}
	return fmt.Errorf("servers add --volume %s printed none of %q:\n%s", at, whys, r.Stdout)
}
