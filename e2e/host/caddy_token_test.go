package host

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/zadykian/ws/internal/e2e"
)

// caddyToken is the DNS token as Caddy's unit gets it.
const caddyToken = "/run/credentials/caddy.service/ws-dns-token"

// caddyJournal gives caddy.service's journal. Its error holds none of it, as a line may hold the
// token.
func caddyJournal(ctx context.Context) (string, error) {
	r := e2e.Run(ctx, "journalctl", "--unit", "caddy.service", "--no-pager", "-o", "cat")
	if err := r.Exits(0); err != nil {
		if errors.Is(err, e2e.ErrBound) {
			return "", fmt.Errorf("caddy's journal: %w", e2e.ErrBound)
		}
		return "", fmt.Errorf("journalctl --unit caddy.service exited %d", r.Code)
	}
	return r.Stdout, nil
}

// tokenKeptOut holds where journald drops the line by which Caddy prints a malformed token, and
// neither Caddy's journal, its environment nor its files hold the one it runs with. Each line of
// the token's file is a pattern, as grep -f reads it. No error names the token.
func tokenKeptOut(ctx context.Context) error {
	b, err := os.ReadFile(caddyToken)
	if err != nil {
		return err
	}
	if len(b) == 0 {
		return errors.New(caddyToken + " is empty")
	}
	token := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	holdsToken := func(text string) bool {
		return slices.ContainsFunc(token, func(p string) bool { return strings.Contains(text, p) })
	}
	if err := holds(regexp.MustCompile(regexp.QuoteMeta("API token .* appears invalid")),
		"systemctl", "show", "--value", "-p", "LogFilterPatterns", "caddy.service")(ctx); err != nil {
		return err
	}
	journal, err := caddyJournal(ctx)
	if err != nil {
		return err
	}
	n := 0
	for line := range strings.Lines(journal) {
		if holdsToken(strings.TrimSuffix(line, "\n")) {
			n++
		}
	}
	if n > 0 {
		return fmt.Errorf("caddy's journal holds the DNS token in %d lines", n)
	}
	pid, err := text(ctx, "systemctl", "show", "-P", "MainPID", "caddy.service")
	if err != nil {
		return err
	}
	// A file that cannot be read holds no token, as grep's error took it.
	environ, err := os.ReadFile("/proc/" + pid + "/environ") //nolint:gosec // Caddy's process, by systemd's MainPID
	if err == nil && holdsToken(string(environ)) {
		return errors.New("caddy's environment holds the DNS token")
	}
	for _, dir := range []string{"/etc/caddy", "/var/lib/caddy"} {
		if file := fileHolding(dir, holdsToken); file != "" {
			return fmt.Errorf("%s holds the DNS token", file)
		}
	}
	return nil
}

// noRecord holds where the runner has no tailnet address, so that Caddy's module looked for one in
// vain and wrote no record to the domain's real zone.
func noRecord(ctx context.Context) error {
	// ip fails on a missing tailscale0, which holds no address either.
	addr, err := said(ctx, "ip", "-4", "-o", "addr", "show", "dev", "tailscale0")
	if err != nil {
		return err
	}
	if addr != "" {
		return fmt.Errorf("tailscale0 holds an address: %q", addr)
	}
	journal, err := caddyJournal(ctx)
	if err != nil {
		return err
	}
	if !strings.Contains(journal, "initial IP lookup failed") {
		return errors.New("caddy's journal holds no line of initial IP lookup failed")
	}
	if strings.Contains(journal, "updating DNS record") {
		return errors.New("caddy's journal holds a line of updating DNS record")
	}
	return nil
}

// fileHolding gives the first regular file under dir that holds the token, or "" where none does.
// A file that cannot be read holds none, as grep -r went past it, and links are not followed.
func fileHolding(dir string, holdsToken func(string) bool) string {
	found := ""
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return nil //nolint:nilerr // grep -r goes past what it cannot read
		}
		if b, err := os.ReadFile(path); err == nil && holdsToken(string(b)) { //nolint:gosec // a file of Caddy's
			found = path
			return filepath.SkipAll
		}
		return nil
	})
	return found
}
