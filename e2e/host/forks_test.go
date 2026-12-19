// Package host holds the host job's e2e cases, which it runs as root on the host that it set up,
// main running.
package host

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// forkGroup is a group of the fork service's cases, a scripted case of its name.
type forkGroup struct {
	name  string
	cases func(t *testing.T)
}

// forkGroups are the fork service's groups, in order. Each takes the host as the one before left
// it, and 10-list leads each job's, as it checks the service and its plan.
var forkGroups = []forkGroup{
	{"10-list", forkList},
	{"20-create", forkCreate},
	{"30-exec", forkExec},
	{"40-tables", forkTables},
	{"50-mounts", forkMounts},
	{"60-volume", forkVolume},
	{"80-idle", forkIdle},
	{"90-sem", forkSem},
	{"91-mark", forkMark},
	{"92-claude-session", forkClaude},
	{"93-rex-session", forkRexSession},
	{"94-rex-reenter", forkReenter},
	{"95-review", forkReview},
}

// The trial repeats 93-rex-session on a cold ble.sh cache in main, as at its first pass, so that
// the session's shell and the action's build the cache at once.
func init() {
	cold := func(t *testing.T) {
		r := e2e.Run(t.Context(), inMain("rm", "-rf", "/root/.cache/blesh", "/usr/share/blesh/cache.d/0")...)
		t.Logf("cleared main's ble.sh cache: %d %s", r.Code, r.Stderr)
		forkRexSession(t)
	}
	for range 60 {
		forkGroups = append(forkGroups, forkGroup{"93-rex-session", cold})
	}
}

// forkService runs the groups that p picks as the case "the fork service serves main", a scripted
// case a file of the shell's, in order. It runs nothing where p picks none.
func forkService(t *testing.T, p picked) {
	t.Helper()
	var groups []forkGroup
	for _, g := range forkGroups {
		if p.runs(g.name) {
			groups = append(groups, g)
		}
	}
	if len(groups) == 0 {
		return
	}
	var j journal
	e2e.Cleanup(t, e2e.Bound, j.print)
	e2e.Script(t, "the fork service serves main", func(t *testing.T) {
		for _, g := range groups {
			j.script(t, g.name, g.cases)
		}
	})
}

// journal keeps the fork cases that failed, each with its start and its end. The service names a
// failure of its own in its journal alone, so a cleanup of TestCases prints each case's window of
// it, past the groups of the cases.
type journal struct {
	failed []failure
}

type failure struct {
	name         string
	began, ended time.Time
}

// script runs the scripted case name, and keeps it where it fails. Its first cleanup runs last,
// after the case's drops, whose lines the journal then holds too.
func (j *journal) script(t *testing.T, name string, cases func(t *testing.T)) {
	t.Helper()
	e2e.Script(t, name, func(t *testing.T) {
		began := time.Now()
		t.Cleanup(func() {
			if t.Failed() {
				j.failed = append(j.failed, failure{name, began, time.Now()})
			}
		})
		cases(t)
	})
}

// print prints ws-forks.service's journal from each failed case's start to a second past its end,
// as the cases after it log to the journal too.
func (j *journal) print(ctx context.Context) {
	for _, f := range j.failed {
		r := e2e.Run(ctx, "journalctl", "--no-pager", "-n", "400", "--since", fmt.Sprintf("@%d", f.began.Unix()),
			"--until", fmt.Sprintf("@%d", f.ended.Unix()+1), "-u", "ws-forks.service")
		e2e.Group("ws-forks.service since "+f.name+" began", r.Stdout+r.Stderr)
	}
}
