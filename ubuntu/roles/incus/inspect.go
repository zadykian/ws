package incus

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/values"
)

// hostOnly are the files that no guest holds: the clone, the signing key, and what a guest's
// secrets' run wrote of old.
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
	guest := Exec{M: m, Name: name}
	if _, err := guest.Script(ctx, Read, "true"); err != nil {
		return []string{say("runs no command, so no read of it holds: %v", err)}
	}
	var problems []string
	out, err := guest.Script(ctx, Read, "systemctl list-units --state=failed --no-legend --plain")
	switch {
	case err != nil:
		problems = append(problems, say("lists no failed units: %v", err))
	case len(strings.TrimSpace(string(out))) > 0:
		problems = append(problems, say("has failed units: %s", firstWords(out)))
	}
	out, err = guest.Script(ctx, Read, heldScript, hostOnly...)
	if err != nil {
		problems = append(problems, say("lists no file of the host's: %v", err))
	}
	for _, line := range strings.Split(string(out), "\n") {
		// A line that names no file of the list is the guest's own text, which goes unprinted.
		if slices.Contains(hostOnly, line) {
			problems = append(problems, say("holds %s", line))
		}
	}
	for _, p := range absent {
		if found, err := finds(ctx, guest, p.script); err != nil {
			problems = append(problems, say("did not answer %q: %v", p.script, err))
		} else if found {
			problems = append(problems, say("%s", p.problem))
		}
	}
	miserc := `grep -qxF 'ws = ["guest"]' /etc/mise/miserc.toml`
	if found, err := finds(ctx, guest, miserc); err != nil {
		problems = append(problems, say("did not answer %q: %v", miserc, err))
	} else if !found {
		problems = append(problems, say("holds a miserc whose env is not guest alone"))
	}
	return problems
}

// finds runs the script in the guest, and reports whether it exits 0. Another exit status is no
// find, but one past 128, which says that a signal ended the script or incus, is no answer.
func finds(ctx context.Context, guest Exec, script string) (bool, error) {
	_, err := guest.Script(ctx, Read, script)
	var exit *Exit
	if errors.As(err, &exit) && exit.Code <= 128 {
		return false, nil
	}
	return err == nil, err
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
