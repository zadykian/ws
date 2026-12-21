package host

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// forkVolume holds the cases of claude's volume, which a snapshot of main leaves out, and which a
// fork of main writes through main's links.
func forkVolume(t *testing.T) {
	const (
		file     = "/root/.claude/projects/ws-ci-vol"
		dataset  = "ws/custom/default_main-claude"
		snapshot = "ws-claude-check"
	)
	e2e.Cleanup(t, boot+5*time.Minute, func(ctx context.Context) {
		e2e.Run(ctx, "incus", "snapshot", "delete", "main", snapshot)
		drop(ctx, "v1")
		e2e.Run(ctx, inMain("rm", "-f", file)...)
	})
	e2e.Check(t, "main's device claude is its volume at /var/lib/ws/claude",
		devices("main", "claude", "source", "main-claude", "path", "/var/lib/ws/claude"))
	e2e.Check(t, "the volume is shifted", printing("true", "incus", "storage", "volume", "get", "ws", "main-claude", "security.shifted"))
	snapshotLeavesOut(t, "main-claude", dataset, snapshot, "")
	e2e.Check(t, "main links its transcripts into the volume",
		printing("/var/lib/ws/claude/projects", inMain("readlink", "/root/.claude/projects")...))
	e2e.Check(t, "main links its login into the volume",
		printing("/var/lib/ws/claude/.credentials.json", inMain("readlink", "/root/.claude/.credentials.json")...))
	e2e.Must(t, "a fork of main writes a transcript", booting(inMain("/usr/local/bin/fork", "--label", "v1", "--", "sh", "-c", "echo F > "+file)...))
	name, err := labelled(t.Context(), "v1")
	e2e.Fatal(t, err)
	e2e.Check(t, "the fork's device claude is main's volume", devices(name, "claude", "source", "main-claude"))
	e2e.Check(t, "main reads the file as root's", func(ctx context.Context) error {
		got, err := text(ctx, inMain("sh", "-c", "cat "+file+" && stat -c %u "+file)...)
		if err != nil {
			return err
		}
		return e2e.Equal(strings.ReplaceAll(got, "\n", " "), "F 0")
	})
	e2e.Must(t, "the service removes the fork", booting(inMain("/usr/local/bin/fork", "--label", "v1", "--rm", "--", "true")...))
	e2e.Check(t, "the fork is gone", func(ctx context.Context) error {
		if err := e2e.Run(ctx, "incus", "info", name).Refused(); err != nil {
			return fmt.Errorf("want no instance %s: %w", name, err)
		}
		return nil
	})
	e2e.Check(t, "the volume stays", volumeKept("main-claude"))
	e2e.Check(t, "main still reads the file", printing("F", inMain("cat", file)...))
}

// snapshotLeavesOut runs the cases of snapshotSteps: a probe that only reads as a Check, and a call
// that makes or deletes the snapshot as a Must.
func snapshotLeavesOut(t *testing.T, volume, dataset, snapshot, root string) {
	t.Helper()
	for _, s := range snapshotSteps(e2e.Run, volume, dataset, snapshot, root) {
		if s.probe {
			e2e.Check(t, s.name, s.call)
		} else {
			e2e.Must(t, s.name, s.call)
		}
	}
}

// volumeKept is a case that holds where the pool lists the custom volume.
func volumeKept(volume string) func(context.Context) error {
	return func(ctx context.Context) error {
		r := e2e.Run(ctx, "incus", "storage", "volume", "list", "ws", "type=custom", "--format", "csv", "--columns", "n")
		if err := r.Exits(0); err != nil {
			return err
		}
		for line := range strings.Lines(r.Stdout) {
			if strings.TrimSuffix(line, "\n") == volume {
				return nil
			}
		}
		return fmt.Errorf("got the custom volumes %q, want one named %s", r.Text(), volume)
	}
}
