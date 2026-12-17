package client

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// The cases write and read a conf through these functions. A server's file is YAML, and a case
// writes each value as the file holds it, in quotes where YAML needs them. A conf's layout lives
// here alone.

// slot matches a line of WS_SLOT, which each server's file holds.
var slot = regexp.MustCompile(`(?m)^WS_SLOT:`)

// confFile gives the path of the server's file in conf.
func confFile(conf, server string) string {
	return conf + "/servers/" + server + "/values.yml"
}

// confAs gives the arguments that run a command on conf: through sudo where conf is in /etc/ws,
// root's, and as the runner elsewhere, as ws macos does.
func confAs(conf string, args ...string) []string {
	if conf == "/etc/ws" || strings.HasPrefix(conf, "/etc/ws/") {
		return append([]string{"sudo"}, args...)
	}
	return args
}

// confWrite puts text's lines, KEY: value each, in the server's file of conf, in place of what it
// held. The file goes, with its directory, where text is empty. A text that holds no WS_SLOT gets
// WS_SLOT: 0 first. It writes in place, through tee, so that the file keeps its inode and its mode.
func confWrite(ctx context.Context, conf, server, text string) error {
	dest := confFile(conf, server)
	dir := filepath.Dir(dest)
	if text == "" {
		err := e2e.Run(ctx, confAs(conf, "rm", "-rf", dir)...).Exits(0)
		// servers/ stays where it holds another server's directory.
		e2e.Run(ctx, confAs(conf, "rmdir", filepath.Dir(dir))...)
		return err
	}
	if err := e2e.Run(ctx, confAs(conf, "mkdir", "-p", dir)...).Exits(0); err != nil {
		return err
	}
	if !slot.MatchString(text) {
		text = "WS_SLOT: 0\n" + text
	}
	return e2e.Cmd{Args: confAs(conf, "tee", dest), Stdin: strings.NewReader(text)}.Run(ctx).Exits(0)
}

// confPrint gives the lines of the server's file in conf.
func confPrint(conf, server string) (string, error) {
	return read(confFile(conf, server))
}

// confSet handles each line in turn. A KEY: value line takes the place of KEY's first line and
// drops the later ones, or goes at the end where the server's file has no KEY. A bare KEY drops its
// lines.
func confSet(ctx context.Context, conf, server string, lines ...string) error { //nolint:unparam // a conf function names its conf, as confWrite does
	for _, line := range lines {
		text, err := confPrint(conf, server)
		if err != nil {
			return err
		}
		if err := confWrite(ctx, conf, server, setLine(text, line)); err != nil {
			return err
		}
	}
	return nil
}

// setLine gives text with line set, as confSet says.
func setLine(text, line string) string {
	key, _, _ := strings.Cut(line, ":")
	var b strings.Builder
	done := false
	for l := range strings.Lines(text) {
		l = strings.TrimSuffix(l, "\n")
		if strings.HasPrefix(l, key+":") {
			if !done && line != key {
				b.WriteString(line + "\n")
			}
			done = true
			continue
		}
		b.WriteString(l + "\n")
	}
	if !done && line != key {
		b.WriteString(line + "\n")
	}
	return b.String()
}

func TestSetLineSetsTheKeysFirstLineAlone(t *testing.T) {
	t.Parallel()
	text := "WS_SLOT: 0\nWS_TARGET: lan\nWS_CABLE_SERVICE: a\nWS_CABLE_SERVICE: b\n"
	for _, c := range []struct{ line, want string }{
		{"WS_CABLE_SERVICE: c", "WS_SLOT: 0\nWS_TARGET: lan\nWS_CABLE_SERVICE: c\n"},
		{"WS_CABLE_SERVICE", "WS_SLOT: 0\nWS_TARGET: lan\n"},
		{"WS_REMOTE_SSH_PORT: 22022", text + "WS_REMOTE_SSH_PORT: 22022\n"},
		{"WS_REMOTE_SSH_PORT", text},
		{"WS_TARGET: cloud", "WS_SLOT: 0\nWS_TARGET: cloud\nWS_CABLE_SERVICE: a\nWS_CABLE_SERVICE: b\n"},
	} {
		if err := e2e.Equal(setLine(text, c.line), c.want); err != nil {
			t.Errorf("%s: %v", c.line, err)
		}
	}
	if err := e2e.Equal(setLine("WS_SLOT: 1", "WS_SLOT: 2"), "WS_SLOT: 2\n"); err != nil {
		t.Errorf("a file of no last newline: %v", err)
	}
}
