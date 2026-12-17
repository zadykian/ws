package e2e

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// on is -e2e. A flag passes through sudo, which drops a variable.
var on = flag.Bool("e2e", false, "run the e2e tests, which act on the machine that runs them")

// Gate skips t unless the test binary runs with -e2e. Every top-level e2e test calls it first.
func Gate(t *testing.T) {
	t.Helper()
	if !*on {
		t.Skip("an e2e test runs with -e2e alone")
	}
}

// Must runs a call that changes state as the case name. Where it fails, the test that holds it
// stops, and the cases after it do not run.
func Must(t *testing.T, name string, call func(context.Context) error) {
	t.Helper()
	if !grouped(t, name, func(t *testing.T) { report(t, name, call(t.Context())) }) {
		t.FailNow()
	}
}

// Check runs a probe that only reads as the case name. Where it fails, the test goes on, unless
// the probe hit its bound.
func Check(t *testing.T, name string, probe func(context.Context) error) {
	t.Helper()
	bound := false
	grouped(t, name, func(t *testing.T) {
		err := probe(t.Context())
		bound = errors.Is(err, ErrBound)
		report(t, name, err)
	})
	if bound {
		t.FailNow()
	}
}

// Try runs a probe of a service outside the runner as the case name. Where it fails, the case
// skips and warns, and the test goes on.
func Try(t *testing.T, name string, probe func(context.Context) error) {
	t.Helper()
	grouped(t, name, func(t *testing.T) {
		if err := probe(t.Context()); err != nil {
			annotate("warning", name)
			t.Skip(err)
		}
	})
}

// Script runs a scripted case, as a shell case's file was: its cases are subtests of it, in its
// group. Where one of them stops it, the test that holds it stops too. A skip stops it alone, and
// a script that -test.run leaves out lets its test go on.
func Script(t *testing.T, name string, cases func(t *testing.T)) {
	t.Helper()
	ended := false
	passed := grouped(t, name, func(t *testing.T) {
		cases(t)
		ended = true
	})
	if !passed && !ended {
		t.FailNow()
	}
}

// Cleanup registers f to run as t ends, on a context of its own bound, as t's own is done before
// its cleanups run.
func Cleanup(t testing.TB, bound time.Duration, f func(context.Context)) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(ctx, bound)
		defer cancel()
		f(ctx)
	})
}

// Group prints text under its name, as the journal of a failed case, in Actions in a group of its
// own. Groups do not nest, so it suits a top-level test's cleanup, where no case's group is open.
func Group(name, text string) {
	fmt.Print(group(actions(), name, text))
}

// group gives text under its name, in a group where folds is set.
func group(folds bool, name, text string) string {
	text = strings.TrimRight(text, "\n")
	if folds {
		return "::group::" + name + "\n" + text + "\n::endgroup::\n"
	}
	return name + ":\n" + text + "\n"
}

// grouped runs f as the subtest name. In Actions, a case of a top-level test prints in a group of
// its name. Groups do not nest, so a scripted case's cases print in its group.
func grouped(t *testing.T, name string, f func(t *testing.T)) bool {
	t.Helper()
	group := actions() && !strings.Contains(t.Name(), "/")
	if group {
		fmt.Println("::group::" + name)
	}
	ok := t.Run(name, f)
	if group {
		fmt.Println("::endgroup::")
	}
	return ok
}

// report fails the case name where err is set.
func report(t *testing.T, name string, err error) {
	t.Helper()
	if err != nil {
		annotate("error", name+": "+err.Error())
		t.Error(err)
	}
}

// annotate prints an annotation of the level in Actions, its text escaped as a workflow command
// needs, so that a line of the tails does not end it.
func annotate(level, text string) {
	if actions() {
		text = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(text)
		fmt.Printf("::%s::%s\n", level, text)
	}
}

func actions() bool { return os.Getenv("GITHUB_ACTIONS") == "true" }
