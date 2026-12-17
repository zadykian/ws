package host

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// historyDB is main's database of atuin's history, on the volume that its forks share.
const historyDB = "/var/lib/ws/history/history.db"

// forkHistory holds the cases of the history volume. A command typed in a fork's bash reaches
// main's database. Two forks write into it at once and leave it whole, and the volume outlives the
// forks.
func forkHistory(t *testing.T) {
	dropping(t, "y1", "y2", "y3")
	ctx := t.Context()
	e2e.Check(t, "main's device history is its volume at /var/lib/ws/history",
		devices("main", "history", "source", "main-history", "path", "/var/lib/ws/history"))
	e2e.Check(t, "the volume is shifted", printing("true", "incus", "storage", "volume", "get", "ws", "main-history", "security.shifted"))
	e2e.Must(t, "a fork of main is made", booting(inMain("/usr/local/bin/fork", "--label", "y1", "--", "true")...))
	one, err := labelled(ctx, "y1")
	halt(t, err)
	e2e.Check(t, "the fork's device history is main's volume", devices(one, "history", "source", "main-history"))
	e2e.Must(t, "a command typed in the fork's bash runs", func(ctx context.Context) error { return typed(ctx, one) })
	e2e.Check(t, "main's atuin finds the fork's command", found)
	e2e.Must(t, "a second fork of main is made", booting(inMain("/usr/local/bin/fork", "--label", "y2", "--", "true")...))
	e2e.Must(t, "a third fork of main is made", booting(inMain("/usr/local/bin/fork", "--label", "y3", "--", "true")...))
	e2e.Must(t, "two forks write 100 entries each at once", func(ctx context.Context) error {
		two, err := labelled(ctx, "y2")
		if err != nil {
			return err
		}
		three, err := labelled(ctx, "y3")
		if err != nil {
			return err
		}
		return atOnce(ctx, two, three)
	})
	e2e.Check(t, "main reads all 200 entries from a whole database", func(ctx context.Context) error {
		return prints(ctx, "200\nok", inMain("python3", "-I", "-c", `import sqlite3, sys
db = sqlite3.connect(sys.argv[1])
print(db.execute("select count(*) from history where command like ?", ("echo ws-ci-race-%",)).fetchone()[0])
print(db.execute("pragma integrity_check").fetchone()[0])`, historyDB)...)
	})
	drop(ctx, "y1", "y2", "y3")
	e2e.Check(t, "the volume stays", volumeKept("main-history"))
	e2e.Check(t, "main's atuin still finds the fork's command", found)
}

// atuinIn runs a command in the fork through main, with the env that ws's bashrc gives atuin. It
// adds a session of the fork's name, which atuin's commands need outside a shell's hooks.
func atuinIn(ctx context.Context, fork string, args ...string) e2e.Result {
	return inFork(ctx, fork, append([]string{"env", "-i", "HOME=/root", "PATH=/usr/local/bin:/usr/bin:/bin",
		"ATUIN_SESSION=" + fork, "ATUIN_CONFIG_DIR=/etc/ws/atuin", "ATUIN_DB_PATH=" + historyDB}, args...)...)
}

// typed types a command and exit into an interactive bash of the fork under a pty, as ble.sh loads
// on no pipe. bash reads root's ~/.bashrc, so ws's bashrc and atuin's hooks.
func typed(ctx context.Context, fork string) error {
	return e2e.Cmd{
		Args: forkExecArgs(fork, "env", "-i", "HOME=/root", "USER=root", "LANG=C.UTF-8", "TERM=xterm",
			"PATH=/usr/local/bin:/usr/bin:/bin", "script", "-qec", "bash -i", "/dev/null"),
		Bound: boot,
		Stdin: strings.NewReader("echo ws-ci-history-1\nexit\n"),
	}.Run(ctx).Exits(0)
}

// found holds where main's atuin finds the typed command. atuin's history start writes the row as
// the command starts, so no retry waits for it.
func found(ctx context.Context) error {
	r := e2e.Run(ctx, inMain("env", "-i", "HOME=/root", "ATUIN_SESSION=ws-ci", "ATUIN_CONFIG_DIR=/etc/ws/atuin",
		"ATUIN_DB_PATH="+historyDB, "/usr/local/bin/atuin", "search", "--cmd-only", "ws-ci-history-1")...)
	if err := r.Exits(0); err != nil {
		return err
	}
	for line := range strings.Lines(r.Stdout) {
		if strings.TrimSuffix(line, "\n") == "echo ws-ci-history-1" {
			return nil
		}
	}
	return fmt.Errorf("got atuin's lines %q, want echo ws-ci-history-1", r.Text())
}

// writes makes 100 entries in the fork, each by atuin's start and end, as a shell's hooks do.
func writes(ctx context.Context, fork string) error {
	return atuinIn(ctx, fork, "bash", "-c", `for i in $(seq 100); do
        id=$(atuin history start -- "echo ws-ci-race-$ATUIN_SESSION-$i") && atuin history end --exit 0 "$id" || exit 1
    done`).Exits(0)
}

// atOnce runs writes in the two forks at the same time, and holds where both pass.
func atOnce(ctx context.Context, first, second string) error {
	done := make(chan error, 1)
	go func() { done <- writes(ctx, second) }()
	err := writes(ctx, first)
	return errors.Join(err, <-done)
}
