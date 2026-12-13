package incus

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/values"
)

// inspectLimit bounds each read of a guest, so a guest that hangs leaves the doctor's check time to
// report the others.
var inspectLimit = 10 * time.Second

// hostOnly are the files that no guest holds: the clone, the signing key, and what a guest's
// secrets' run wrote of old. Keep it in step with held of ubuntu/checks/held.sh.
var hostOnly = []string{"/etc/ws/git-tokens.toml", "/var/lib/ws/secrets", "/etc/ws/gh-token", "/etc/ws/env",
	"/etc/otelcol-contrib/claude.env", "/root/.ssh/ws-sign"}

// The reads that a guest passes where its script finds nothing, each printed as its problem. No
// script prints a line of a guest's file: each grep is quiet.
var absent = []struct{ script, problem string }{
	{`grep -rqs 'PRIVATE KEY' /root/.ssh`, "holds a private key under /root/.ssh"},
	{`grep -qsE 'gh[oprsu]_[A-Za-z0-9]{36}|github_pat_' /root/.config/gh/hosts.yml`, "holds a GitHub token in gh's hosts.yml"},
	{`test -e /usr/local/sbin/ikeward`, "holds the VPN: test -e /usr/local/sbin/ikeward"},
	{`ip link show ikeward0 >/dev/null 2>&1`, "holds the VPN: ip link show ikeward0"},
	{`systemctl is-active --quiet strongswan`, "holds the VPN: systemctl is-active --quiet strongswan"},
}

// heldScript prints each of its arguments that exists in the guest.
const heldScript = `for f do if test -e "$f"; then printf '%s\n' "$f"; fi; done`

// Inspect returns the problems of one guest, each a line that names it. A guest that is not
// running, or runs no command, stops there, as each later read would pass where incus fails. It
// reads no value that the host sealed, and prints no line of a guest's file.
func Inspect(ctx context.Context, m effect.Machine, held []Instance, g values.Guest) []string {
	name := g.Name
	say := func(format string, a ...any) string { return "the guest " + name + " " + fmt.Sprintf(format, a...) }
	i := slices.IndexFunc(held, func(i Instance) bool { return i.Name == name })
	switch {
	case i < 0:
		return []string{say("is missing")}
	case held[i].Status != "Running":
		return []string{say("is %s, not Running", held[i].Status)}
	}
	if _, err := execIn(ctx, m, inspectLimit, name, "true"); err != nil {
		return []string{say("runs no command, so no read of it holds: %v", fromGuest(err))}
	}
	var problems []string
	out, err := execIn(ctx, m, inspectLimit, name, "systemctl list-units --state=failed --no-legend --plain")
	switch {
	case err != nil:
		problems = append(problems, say("lists no failed units: %v", fromGuest(err)))
	case len(strings.TrimSpace(string(out))) > 0:
		problems = append(problems, say("has failed units: %s", firstWords(out)))
	}
	out, err = execIn(ctx, m, inspectLimit, name, heldScript, hostOnly...)
	if err != nil {
		problems = append(problems, say("lists no file of the host's: %v", fromGuest(err)))
	}
	for _, line := range strings.Split(string(out), "\n") {
		// A line that names no file of the list is the guest's own text, which goes unprinted.
		if slices.Contains(hostOnly, line) {
			problems = append(problems, say("holds %s", line))
		}
	}
	for _, p := range absent {
		if found, err := finds(ctx, m, name, p.script); err != nil {
			problems = append(problems, say("did not answer %q: %v", p.script, err))
		} else if found {
			problems = append(problems, say("%s", p.problem))
		}
	}
	miserc := `grep -qxF 'ws = ["guest"]' /etc/mise/miserc.toml`
	if found, err := finds(ctx, m, name, miserc); err != nil {
		problems = append(problems, say("did not answer %q: %v", miserc, err))
	} else if !found {
		problems = append(problems, say("holds a miserc whose env is not guest alone"))
	}
	return problems
}

// finds runs the script in the guest, and reports whether it exits 0. An exit status above 0 is no
// find, and a run with none, as one that timed out, an error.
func finds(ctx context.Context, m effect.Machine, name, script string) (bool, error) {
	_, err := execIn(ctx, m, inspectLimit, name, script)
	if err == nil {
		return true, nil
	}
	if code, ok := exitCode(err); ok && code > 0 {
		return false, nil
	}
	return false, fromGuest(err)
}

// firstWords returns the first word of each line of out, joined, with no control character.
func firstWords(out []byte) string {
	var words []string
	for _, line := range strings.Split(string(out), "\n") {
		if f := strings.Fields(line); len(f) > 0 {
			words = append(words, printable(f[0]))
		}
	}
	return strings.Join(words, ", ")
}
