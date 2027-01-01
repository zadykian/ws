package secrets_test

import (
	"os"
	"strings"
	"testing"
)

// away takes origin out of reach, as an outage of GitHub's does, and returns what brings it back.
func (f *fixture) away() (back func()) {
	moved := f.origin + ".away"
	if err := os.Rename(f.origin, moved); err != nil {
		f.t.Fatal(err)
	}
	return func() {
		if err := os.Rename(moved, f.origin); err != nil {
			f.t.Fatal(err)
		}
	}
}

// A run by hand may mend the host's network, so it goes on with the clone in place and says how old
// that is. It records the commit that ran, so the timer runs the newer one after the outage.
func TestTaskRunsOnTheCloneInPlaceWithoutOrigin(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.fetched()
	old := f.git(f.clone(), "rev-parse", "HEAD")
	line := "secrets: cannot fetch " + f.origin + ": going on with the clone in place, whose last commit is of " +
		f.git(f.clone(), "log", "-1", "--format=%ci") + "\n"
	f.push("root = true\nif_missing = \"error\"\n")
	back := f.away()
	bootstrap := "-C " + f.side + " -E ws,secrets bootstrap"
	if code, out := f.run(); code != 0 || !strings.Contains(out, line) {
		t.Errorf("the run exits %d, want 0 and %q:\n%s", code, line, out)
	}
	if got := f.log("mise"); got != bootstrap+"\n" {
		t.Errorf("mise ran %q, want %q", got, bootstrap)
	}
	if ran, err := os.ReadFile(f.prefix + hostRan); err != nil || string(ran) != old+"\n" {
		t.Errorf("ran holds %q, %v; want the clone's commit %q", ran, err, old)
	}
	f.env["FAKE_STATUS"] = "2"
	if code, out := f.run("plan", "--detailed-exitcode"); code != 2 || !strings.Contains(out, line) {
		t.Errorf("the plan exits %d, want the bootstrap's 2 and %q:\n%s", code, line, out)
	}
	delete(f.env, "FAKE_STATUS")
	back()
	f.env["WS_SECRETS_IF_MOVED"] = "1"
	before := f.log("mise")
	if code, out := f.run(); code != 0 || f.log("mise") == before {
		t.Errorf("the timer's run after the outage exits %d, want 0 and the bootstrap:\n%s", code, out)
	}
	f.cloned()
}

// The timer's run and enroll's apply what moved, and a first run has no clone, so each fails. A
// refused deploy key is no outage, and a clone that differs from origin's main runs in none.
func TestTaskStopsWithoutOrigin(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, want string
		change     func(f *fixture)
	}{
		{"the timer's run", "cannot fetch", func(f *fixture) {
			f.fetched()
			f.env["WS_SECRETS_IF_MOVED"] = "1"
			f.away()
		}},
		{"the first clone", "cannot fetch", func(f *fixture) { f.away() }},
		{"a refused deploy key", "refuses the deploy key: on the Mac, run " + enrollHint, func(f *fixture) {
			f.fetched()
			f.env["WS_SECRETS_REPO"] = "git@github.com:o/r.git"
			f.git(f.clone(), "remote", "set-url", "origin", f.env["WS_SECRETS_REPO"])
		}},
		{"a changed clone", "holds changes of its own", func(f *fixture) {
			f.fetched()
			f.write("fnox.toml", "root = false\n")
			f.away()
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			c.change(f)
			code, out := f.run()
			f.refused(code, out, c.want)
		})
	}
}
