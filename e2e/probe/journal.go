package probe

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// syslogWait is how long a line that logger sends gets to reach rsyslog's file, where it would.
const syslogWait = 2 * time.Second

// forward matches a line of journald's config that sets ForwardToSyslog.
var forward = regexp.MustCompile(`^[[:space:]]*ForwardToSyslog=`)

// tokenShapes are the shapes that the collector's drop-in, tokens.conf, has journald drop
// (ubuntu/roles/otelcol/README.md#the-tokens-shapes).
var tokenShapes = []string{`gh[oprsu]_[A-Za-z0-9]{36,}`, "github_pat_", "sk-ant-", "AGE-SECRET-KEY-1", "PRIVATE KEY"}

// SyslogKeptOut holds where the last ForwardToSyslog of journald's config is no. A line that logger
// sends now then stays out of rsyslog's file (ubuntu/roles/base/README.md#the-journal).
func SyslogKeptOut(ctx context.Context) error {
	r := e2e.Run(ctx, "systemd-analyze", "cat-config", "systemd/journald.conf")
	if err := r.Exits(0); err != nil {
		return err
	}
	last := lastLine(r.Stdout, forward)
	mark := "ws-journal-" + strings.ToLower(rand.Text()[:8])
	if err := e2e.Run(ctx, "logger", "-p", "user.info", "-t", "ws-journal", mark).Exits(0); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(syslogWait):
	}
	if err := e2e.Equal(last, "ForwardToSyslog=no"); err != nil {
		return fmt.Errorf("the last ForwardToSyslog of journald's config: %w", err)
	}
	// A file that cannot be read holds no line, as grep -s took it.
	if syslog, err := os.ReadFile("/var/log/syslog"); err == nil && strings.Contains(string(syslog), mark) {
		return fmt.Errorf("rsyslog's file holds the line %s that logger sent", mark)
	}
	return nil
}

// JournalFilters holds where journald drops the unit's lines with each of a token's shapes.
func JournalFilters(ctx context.Context, unit string) error {
	r := e2e.Run(ctx, "systemctl", "show", "--value", "-p", "LogFilterPatterns", unit)
	if err := r.Exits(0); err != nil {
		return err
	}
	for _, shape := range tokenShapes {
		if !strings.Contains(r.Stdout, shape) {
			return fmt.Errorf("%s's LogFilterPatterns hold no %s, but %q", unit, shape, r.Text())
		}
	}
	return nil
}

// lastLine gives the last line of text that re matches, or "" where none does.
func lastLine(text string, re *regexp.Regexp) string {
	last := ""
	for line := range strings.Lines(text) {
		if line = strings.TrimSuffix(line, "\n"); re.MatchString(line) {
			last = line
		}
	}
	return last
}
