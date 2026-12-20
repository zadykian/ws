package guest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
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
		e2e.Check(t, "zsh's history is the session's, with no file", historyClean)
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

// interactive runs the lines in an interactive zsh on a pipe, as a user types them, with only a
// home and the system's PATH. zsh runs its hooks on a pipe too, atuin's among them.
func interactive(ctx context.Context, lines ...string) e2e.Result {
	return e2e.Cmd{Args: append(slices.Clone(asRoot), "zsh", "-i"), Stdin: strings.NewReader(strings.Join(lines, "\n") + "\n"),
		Show: io.Discard}.Run(ctx)
}

// historyClean holds where zsh's own history is the session's. Up reaches the last command, and no
// history file holds it after the shell's exit (ubuntu/roles/shell/README.md#the-history).
func historyClean(ctx context.Context) error {
	token := "ghp_" + madeUp() + "abcd"
	r := interactive(ctx, "echo "+token+" >/dev/null", `print -r -- "histfile=${+HISTFILE} last=$(fc -ln -1)"`, "exit 0")
	if err := r.Exits(0); err != nil {
		return err
	}
	if !strings.Contains(r.Stdout, "histfile=0 last=echo "+token+" >/dev/null\n") {
		return fmt.Errorf("zsh -i sets HISTFILE, or its history lacks its last command: %q", r.Stdout)
	}
	for _, file := range []string{"/root/.zsh_history", "/root/.histfile", "/root/.bash_history"} {
		body, err := os.ReadFile(file) //nolint:gosec // a history file of root's, named above
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if strings.Contains(string(body), token) {
			return fmt.Errorf("%s holds the made-up token", file)
		}
	}
	return nil
}

// atuinClean holds where atuin's database, on the history volume, drops a line with a token's shape
// by its history_filter. The filter matches a heredoc's body too, and the line after them stays
// (internal/shellcfg/README.md#the-history).
func atuinClean(ctx context.Context) error {
	const db = "/var/lib/ws/history/history.db"
	// 32 characters, which atuin's own secrets_filter lets pass, so history_filter alone drops it.
	token := "ghp_" + madeUp()
	keptLine := "echo kept-" + madeUp() + " >/dev/null"
	if err := interactive(ctx, "echo "+token+" >/dev/null", "cat <<EOF >/dev/null", token+"b", "EOF", keptLine,
		"exit 0").Exits(0); err != nil {
		return err
	}
	rows, err := text(ctx, "python3", "-I", "-c", held, db, token, keptLine)
	if err != nil {
		return err
	}
	if err := e2e.Equal(rows, "0 1"); err != nil {
		return fmt.Errorf("rows that hold the token and the kept line: %w", err)
	}
	return nil
}
