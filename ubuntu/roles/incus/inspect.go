package incus

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/fault"
	"github.com/zadykian/ws/ubuntu/values"
)

// hostOnly are the files that a host's run writes and no guest holds: the secrets' clone, and the
// endpoint of claude's metrics.
var hostOnly = []string{"/var/lib/ws/secrets", "/etc/otelcol-contrib/claude.env"}

// The reads that a guest passes where its script finds nothing, each printed as its problem. No
// script prints a line of a guest's file: each grep is quiet.
var absent = []struct{ script, subject, problem string }{
	{`grep -rqs 'PRIVATE KEY' /root/.ssh`, "holds a key", "holds a private key under /root/.ssh"},
	{`grep -qsE 'gh[oprsu]_[A-Za-z0-9]{36}|github_pat_' /root/.config/gh/hosts.yml`, "holds a token", "holds a GitHub token in gh's hosts.yml"},
	{`test -e /usr/local/sbin/ikeward`, "holds the VPN", "holds the VPN: test -e /usr/local/sbin/ikeward"},
	{`ip link show ikeward0 >/dev/null 2>&1`, "holds the VPN", "holds the VPN: ip link show ikeward0"},
	{`systemctl is-active --quiet strongswan`, "holds the VPN", "holds the VPN: systemctl is-active --quiet strongswan"},
}

const (
	// maxFailed is how many subjects a guest's failed units give, and maxUnit how long a name is, as
	// systemd bounds it. The guest's own words set the count, and the bot's file keeps each subject.
	maxFailed = 50
	maxUnit   = 255
	// noAnswer is the subject of each read that errs.
	noAnswer = "no answer"
	// noUnitName stands in a subject for a name that systemd allows no unit.
	noUnitName = "misnamed unit"
)

// unitName is a name that systemd allows a unit of a type that can fail. The guest's root can list
// any other word, as a link, which the bot's message would hold.
var unitName = regexp.MustCompile(`^[A-Za-z0-9:_.@\\-]+\.(service|socket|mount|automount|swap|timer|path|scope)$`)

// heldScript prints each of its arguments that exists in the guest.
const heldScript = `for f do if test -e "$f"; then printf '%s\n' "$f"; fi; done`

// Inspect returns the faults of one guest, each of which names it. A guest that is not
// running, or runs no command, stops there, as each later read would pass where incus fails. It
// reads no value that the host sealed, and prints no line of a guest's file.
func Inspect(ctx context.Context, m effect.Machine, held []Instance, g values.Guest) []fault.Fault {
	name := g.Name
	say := func(subject, format string, a ...any) fault.Fault {
		return fault.Fault{Subject: name + ": " + subject, Text: "the guest " + name + " " + fmt.Sprintf(format, a...)}
	}
	i := slices.IndexFunc(held, func(i Instance) bool { return i.Name == name })
	switch {
	case i < 0:
		return []fault.Fault{say("missing", "is missing")}
	case held[i].Status != "Running":
		return []fault.Fault{say("down", "is %s, not Running", held[i].Status)}
	}
	guest := Exec{M: m, Name: name}
	if _, err := guest.Script(ctx, Read, "true"); err != nil {
		return []fault.Fault{say(noAnswer, "runs no command, so no read of it holds: %v", err)}
	}
	var faults []fault.Fault
	out, err := guest.Script(ctx, Read, "systemctl list-units --state=failed --no-legend --plain")
	if err != nil {
		faults = append(faults, say(noAnswer, "lists no failed units: %v", err))
	} else {
		units := failedUnits(out)
		for n, unit := range slices.Sorted(maps.Keys(units)) {
			if n == maxFailed {
				faults = append(faults, fault.Fault{Text: fmt.Sprintf("the guest %s lists more failed units, %d in all", name, len(units))})
				break
			}
			faults = append(faults, say(unit+" failed", "has a failed unit: %s", strings.Join(units[unit], ", ")))
		}
	}
	out, err = guest.Script(ctx, Read, heldScript, hostOnly...)
	if err != nil {
		faults = append(faults, say(noAnswer, "lists no file of the host's: %v", err))
	}
	for _, line := range strings.Split(string(out), "\n") {
		// A line that names no file of the list is the guest's own text, which goes unprinted.
		if slices.Contains(hostOnly, line) {
			faults = append(faults, say("holds the host's files", "holds %s", line))
		}
	}
	for _, p := range absent {
		if found, err := finds(ctx, guest, p.script); err != nil {
			faults = append(faults, say(noAnswer, "did not answer %q: %v", p.script, err))
		} else if found {
			faults = append(faults, say(p.subject, "%s", p.problem))
		}
	}
	miserc := `grep -qxF 'ws = ["guest"]' /etc/mise/miserc.toml`
	if found, err := finds(ctx, guest, miserc); err != nil {
		faults = append(faults, say(noAnswer, "did not answer %q: %v", miserc, err))
	} else if !found {
		faults = append(faults, say("wrong mise env", "holds a miserc whose env is not guest alone"))
	}
	return faults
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

// failedUnits returns the units that open the lines of out, by the name that a subject gives each,
// with no control character. systemd-run names a unit anew at each run, so those share run-*, and
// the names that are no unit's share noUnitName.
func failedUnits(out []byte) map[string][]string {
	units := map[string][]string{}
	for line := range strings.Lines(string(out)) {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		unit := printable(f[0])
		name := unit
		switch {
		case len(unit) > maxUnit || !unitName.MatchString(unit):
			name, unit = noUnitName, unit[:min(len(unit), maxUnit)]
		case strings.HasPrefix(unit, "run-"):
			name = "run-*"
		}
		units[name] = append(units[name], unit)
	}
	return units
}
