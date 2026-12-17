package client

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"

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
