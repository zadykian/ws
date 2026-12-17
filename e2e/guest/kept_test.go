package guest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// held is the Python that prints how many rows of atuin's database, its first argument, hold each
// of the other arguments.
const held = `import sqlite3, sys
db = sqlite3.connect(sys.argv[1])
held = "select count(*) from history where instr(command, ?) > 0"
print(*(db.execute(held, (text,)).fetchone()[0] for text in sys.argv[2:]))`

// kept checks the places that keep text, the journal last: none holds a line with a token's shape.
func kept(t *testing.T) {
	t.Helper()
	e2e.Script(t, "the history, claude's files and the journal keep no token's shape", func(t *testing.T) {
		e2e.Check(t, "bash's history keeps no line with a token's shape", historyClean)
		e2e.Check(t, "atuin's history keeps no line with a token's shape", atuinClean)
		// claude keeps a session's transcript for the days that its settings name. A daily timer runs
		// the history command, which exits 0 where no history file is there yet
		// (ubuntu/roles/claude/README.md#what-claude-keeps).
		e2e.Check(t, "the history timer is enabled and waits",
			ran("systemctl", "is-active", "--quiet", "ws-claude-history.timer"))
		e2e.Must(t, "the history service runs", ran("systemctl", "start", "ws-claude-history.service"))
		// journald forwards nothing to rsyslog and drops the collector's lines with a token's shape.
		journalKept(t)
	})
}

// madeUp gives 32 random hex digits, the body of a made-up token.
func madeUp() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// interactive runs the lines in an interactive bash on a pipe, with HISTFILE set, as a user types
// them. Its end is not read, as the shell's || true did not read it.
func interactive(ctx context.Context, histfile string, lines ...string) {
	_ = e2e.Cmd{Args: []string{"env", "HISTFILE=" + histfile, "bash", "-i"},
		Stdin: strings.NewReader(strings.Join(lines, "\n") + "\n")}.Run(ctx)
}

// historyClean holds where root's ~/.bashrc keeps a line with a token's shape out of bash's
// history, and the line after it in. It does so through /etc/ws/bashrc
// (ubuntu/roles/shell/README.md#the-history).
func historyClean(ctx context.Context) (err error) {
	dir, err := os.MkdirTemp("", "ws-history.")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	token := "ghp_" + madeUp() + "abcd"
	interactive(ctx, dir+"/history", "echo "+token+" >/dev/null", "cat <<EOF >/dev/null", token+"b", "EOF",
		"echo kept >/dev/null", "exit")
	history, err := os.ReadFile(dir + "/history") //nolint:gosec // the history of the case's own bash
	if err != nil {
		return err
	}
	if strings.Contains(string(history), token) {
		return errors.New("bash's history holds the made-up token")
	}
	if !slices.Contains(strings.Split(string(history), "\n"), "echo kept >/dev/null") {
		return fmt.Errorf("bash's history lacks the line after the token's:\n%s", history)
	}
	return nil
}

// atuinClean holds where atuin's database, on the history volume, drops the same lines by its
// history_filter. The filter matches a heredoc's body too, and the line after them stays
// (internal/shellcfg/README.md#the-history). bash runs atuin's hooks with no ble.sh on a pipe.
func atuinClean(ctx context.Context) error {
	const db = "/var/lib/ws/history/history.db"
	// 32 characters, which atuin's own secrets_filter lets pass, so history_filter alone drops it.
	token := "ghp_" + madeUp()
	keptLine := "echo kept-" + madeUp() + " >/dev/null"
	// A one-line token reaches atuin by ble.sh's hook in a terminal. On a pipe, HISTIGNORE keeps it
	// from atuin's hook, so the case hands it over as ble.sh's hook does.
	if err := e2e.Run(ctx, "env", "ATUIN_SESSION=ws-ci", "ATUIN_CONFIG_DIR=/etc/ws/atuin", "ATUIN_DB_PATH="+db,
		"/usr/local/bin/atuin", "history", "start", "--", "echo "+token+" >/dev/null").Exits(0); err != nil {
		return err
	}
	interactive(ctx, "/dev/null", "cat <<EOF >/dev/null", token+"b", "EOF", keptLine, "exit")
	rows, err := text(ctx, "python3", "-I", "-c", held, db, token, keptLine)
	if err != nil {
		return err
	}
	if err := e2e.Equal(rows, "0 1"); err != nil {
		return fmt.Errorf("rows that hold the token and the kept line: %w", err)
	}
	return nil
}
