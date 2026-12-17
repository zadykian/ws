package e2e

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The cases' tests run a script of cases in a child of this test binary, as TestScript. They
// compare what it prints and how it exits, as case-checks-test.sh did with a script in a shell.

var script = flag.String("script", "", "the script that TestScript runs, in the child of a case's test")

// call is a case that runs a command and wants it to exit 0.
func call(args ...string) func(context.Context) error {
	return func(ctx context.Context) error { return Run(ctx, args...).Exits(0) }
}

// stalled is a case whose command runs past its bound.
func stalled(ctx context.Context) error {
	return Cmd{Args: []string{"sleep", "30"}, Bound: 100 * time.Millisecond}.Run(ctx).Exits(0)
}

// after prints a line past a case, which shows whether the script went on.
func after() { fmt.Println("after") }

var scripts = map[string]func(t *testing.T){
	"must passes": func(t *testing.T) { Must(t, "a case", call("true")); after() },
	"must fails":  func(t *testing.T) { Must(t, "a case", call("false")); after() },
	"try passes":  func(t *testing.T) { Try(t, "a case", call("true")); after() },
	"try fails":   func(t *testing.T) { Try(t, "a case", call("false")); after() },
	"try whole":   func(t *testing.T) { Try(t, "a case", call("test", "a b", "=", "a b")) },
	"check fails": func(t *testing.T) { Check(t, "a case", call("false")); after() },
	"check hits":  func(t *testing.T) { Check(t, "a case", stalled); after() },
	"try hits":    func(t *testing.T) { Try(t, "a case", stalled); after() },
	"gated":       func(t *testing.T) { Gate(t); Must(t, "a case", call("true")) },
	"two lines":   func(t *testing.T) { Check(t, "a case", func(context.Context) error { return errors.New("50%\nb") }) },
	"group":       func(*testing.T) { Group("a journal", "in\n"); after() },
	"script fails": func(t *testing.T) {
		Script(t, "10-case", func(t *testing.T) {
			Must(t, "a call", call("false"))
			fmt.Println("in")
		})
		after()
	},
	"script checks": func(t *testing.T) {
		Script(t, "10-case", func(t *testing.T) {
			Check(t, "a probe", call("false"))
			fmt.Println("in")
		})
		after()
	},
	"script passes": func(t *testing.T) {
		Script(t, "10-case", func(t *testing.T) { Check(t, "a probe", call("true")) })
		after()
	},
	"two scripts": func(t *testing.T) {
		Script(t, "10-case", func(t *testing.T) { Check(t, "a probe", call("true")) })
		Script(t, "20-case", func(t *testing.T) { Check(t, "a probe", call("true")) })
		after()
	},
	"script stops": func(t *testing.T) {
		Script(t, "10-case", func(t *testing.T) {
			Fatal(t, call("false")(t.Context()))
			fmt.Println("in")
		})
		after()
	},
	"script errs": func(t *testing.T) {
		Script(t, "10-case", func(t *testing.T) {
			Error(t, call("false")(t.Context()))
			fmt.Println("in")
		})
		after()
	},
	"script error hits": func(t *testing.T) {
		Script(t, "10-case", func(t *testing.T) {
			Error(t, stalled(t.Context()))
			fmt.Println("in")
		})
		after()
	},
	"script warns": func(t *testing.T) {
		Script(t, "10-case", func(t *testing.T) {
			Fatal(t, nil)
			Error(t, nil)
			Warn(t, "a note")
			fmt.Println("in")
		})
		after()
	},
}

// TestScript runs the script that -script names, in the child that a case's test starts. It skips
// where no script is named, as in make test.
//
//nolint:paralleltest // as an e2e test is, so that its cases' lines print in their order
func TestScript(t *testing.T) {
	if *script == "" {
		t.Skip("the cases' tests run it in a child")
	}
	scripts[*script](t)
}

// state matches a line of go test -v that starts or ends a test. go test prints a subtest's end
// with its parent's.
var state = regexp.MustCompile(`^\s*(?:=== (RUN)\s+|--- (PASS|FAIL|SKIP): )(\S+)`)

// child runs the script in a child of this test binary, in Actions. It gives the lines that a
// case's test compares: the annotations, the tests' starts and ends, after's lines, and the exit
// code.
func child(t *testing.T, name string, flags ...string) string {
	t.Helper()
	args := append([]string{"-test.run=^TestScript$", "-test.v", "-script=" + name}, flags...)
	cmd := exec.CommandContext(t.Context(), os.Args[0], args...) //nolint:gosec // this test binary
	cmd.Env = []string{"GITHUB_ACTIONS=true", "PATH=" + os.Getenv("PATH")}
	out, err := cmd.Output()
	var exit *exec.ExitError
	code := 0
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for line := range strings.Lines(string(out)) {
		line = strings.TrimSuffix(line, "\n")
		if m := state.FindStringSubmatch(line); m != nil {
			kept = append(kept, m[1]+m[2]+" "+m[3])
		} else if strings.HasPrefix(line, "::") || line == "after" || line == "in" {
			kept = append(kept, line)
		}
	}
	return strings.Join(append(kept, fmt.Sprintf("exit %d", code)), "\n")
}

func TestCases(t *testing.T) {
	t.Parallel()
	const fails = "::error::a case: false exited 1, want exit 0"
	// A script's lines start with its own and its case's starts, in the case's group, and end with
	// its exit code.
	ran := func(lines ...string) []string {
		return append([]string{"RUN TestScript", "::group::a case", "RUN TestScript/a_case"}, lines...)
	}
	for _, c := range []struct {
		name, script string
		flags        []string
		want         []string
	}{
		{"a must that passes says ok", "must passes", nil, ran(
			"::endgroup::", "after", "PASS TestScript", "PASS TestScript/a_case", "exit 0")},
		{"a must that fails stops the script", "must fails", nil, ran(
			fails, "::endgroup::", "FAIL TestScript", "FAIL TestScript/a_case", "exit 1")},
		{"a try that passes says ok", "try passes", nil, ran(
			"::endgroup::", "after", "PASS TestScript", "PASS TestScript/a_case", "exit 0")},
		{"a try that fails warns, and the script goes on", "try fails", nil, ran(
			"::warning::a case", "::endgroup::", "after", "PASS TestScript", "SKIP TestScript/a_case",
			"exit 0")},
		{"a try passes its arguments whole", "try whole", nil, ran(
			"::endgroup::", "PASS TestScript", "PASS TestScript/a_case", "exit 0")},
		{"a check that fails fails the test, and the test goes on", "check fails", nil, ran(
			fails, "::endgroup::", "after", "FAIL TestScript", "FAIL TestScript/a_case", "exit 1")},
		{"a check that hits its bound stops the test", "check hits", nil, ran(
			"::error::a case: sleep 30 hit its bound of 100ms, want exit 0", "::endgroup::",
			"FAIL TestScript", "FAIL TestScript/a_case", "exit 1")},
		{"a try that hits its bound warns, and the test goes on", "try hits", nil, ran(
			"::warning::a case", "::endgroup::", "after", "PASS TestScript", "SKIP TestScript/a_case",
			"exit 0")},
		{"an e2e test skips without -e2e", "gated", nil, []string{
			"RUN TestScript", "SKIP TestScript", "exit 0"}},
		{"an e2e test runs with -e2e", "gated", []string{"-e2e"}, ran(
			"::endgroup::", "PASS TestScript", "PASS TestScript/a_case", "exit 0")},
		{"an annotation keeps a failure's lines in one", "two lines", nil, ran(
			"::error::a case: 50%25%0Ab", "::endgroup::", "FAIL TestScript", "FAIL TestScript/a_case",
			"exit 1")},
		{"a group of free text folds in Actions", "group", nil, []string{
			"RUN TestScript", "::group::a journal", "in", "::endgroup::", "after", "PASS TestScript",
			"exit 0"}},
		{"a scripted case's failure stops it and its test, in its group alone", "script fails", nil, []string{
			"RUN TestScript", "::group::10-case", "RUN TestScript/10-case", "RUN TestScript/10-case/a_call",
			"::error::a call: false exited 1, want exit 0", "::endgroup::", "FAIL TestScript",
			"FAIL TestScript/10-case", "FAIL TestScript/10-case/a_call", "exit 1"}},
		{"a scripted case's failed probe lets it and its test go on", "script checks", nil, []string{
			"RUN TestScript", "::group::10-case", "RUN TestScript/10-case", "RUN TestScript/10-case/a_probe",
			"::error::a probe: false exited 1, want exit 0", "in", "::endgroup::", "after",
			"FAIL TestScript", "FAIL TestScript/10-case", "FAIL TestScript/10-case/a_probe", "exit 1"}},
		{"a scripted case that passes lets its test go on", "script passes", nil, []string{
			"RUN TestScript", "::group::10-case", "RUN TestScript/10-case", "RUN TestScript/10-case/a_probe",
			"::endgroup::", "after", "PASS TestScript", "PASS TestScript/10-case",
			"PASS TestScript/10-case/a_probe", "exit 0"}},
		{"a scripted case that -test.run leaves out lets its test go on", "two scripts",
			[]string{"-test.run=^TestScript$/^20-case$"}, []string{
				"RUN TestScript", "::group::10-case", "::endgroup::", "::group::20-case",
				"RUN TestScript/20-case", "RUN TestScript/20-case/a_probe", "::endgroup::", "after",
				"PASS TestScript", "PASS TestScript/20-case", "PASS TestScript/20-case/a_probe", "exit 0"}},
		{"a scripted case's unnamed call that fails stops it and its test", "script stops", nil, []string{
			"RUN TestScript", "::group::10-case", "RUN TestScript/10-case",
			"::error::10-case: false exited 1, want exit 0", "::endgroup::", "FAIL TestScript",
			"FAIL TestScript/10-case", "exit 1"}},
		{"a scripted case's unnamed probe that fails lets it and its test go on", "script errs", nil, []string{
			"RUN TestScript", "::group::10-case", "RUN TestScript/10-case",
			"::error::10-case: false exited 1, want exit 0", "in", "::endgroup::", "after",
			"FAIL TestScript", "FAIL TestScript/10-case", "exit 1"}},
		{"a scripted case's unnamed probe that hits its bound stops it and its test", "script error hits", nil, []string{
			"RUN TestScript", "::group::10-case", "RUN TestScript/10-case",
			"::error::10-case: sleep 30 hit its bound of 100ms, want exit 0", "::endgroup::",
			"FAIL TestScript", "FAIL TestScript/10-case", "exit 1"}},
		{"a scripted case warns in its group and goes on", "script warns", nil, []string{
			"RUN TestScript", "::group::10-case", "RUN TestScript/10-case", "::warning::10-case: a note",
			"in", "::endgroup::", "after", "PASS TestScript", "PASS TestScript/10-case", "exit 0"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got, want := child(t, c.script, c.flags...), strings.Join(c.want, "\n"); got != want {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestCleanupRunsOnALiveContext(t *testing.T) {
	t.Parallel()
	var got Result
	t.Run("a case", func(t *testing.T) {
		Cleanup(t, time.Minute, func(ctx context.Context) { got = Run(ctx, "echo", "cleaned") })
	})
	if err := got.Exits(0); err != nil {
		t.Fatal(err)
	}
	if err := Equal(got.Text(), "cleaned"); err != nil {
		t.Error(err)
	}
}

func TestMask(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		masks bool
		value string
		want  string
	}{
		{"outside Actions it prints nothing", false, "made-up", ""},
		{"in Actions it masks the value", true, "made-up", "::add-mask::made-up\n"},
		{"it masks each line, and no empty one", true, "one\r\n\ntwo\n",
			"::add-mask::one\n::add-mask::two\n"},
		{"it escapes a line as the command's data", true, "50%", "::add-mask::50%25\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if err := Equal(mask(c.masks, c.value), c.want); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestGroupPrintsUnderItsNameOutsideActions(t *testing.T) {
	t.Parallel()
	if err := Equal(group(false, "a journal", "one\ntwo\n\n"), "a journal:\none\ntwo\n"); err != nil {
		t.Error(err)
	}
}
