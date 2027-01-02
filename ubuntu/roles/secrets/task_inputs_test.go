package secrets_test

import (
	"strings"
	"testing"
)

// An input that its role lets be empty is available to mise, which prints the rest by their state.
// The task names each before any change, and the description says where its value comes from.
func TestTaskRefusesAnInputWithNoValue(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{nil, {"plan", "--detailed-exitcode"}} {
		f := newFixture(t)
		f.env["FAKE_INPUTS"] = `[
  {"name": "WS_A", "env": "WS_A", "state": "available"},
  {"name": "WS_B", "env": "WS_B", "state": "empty", "description": "B, as ubuntu/roles/b/README.md says"},
  {"name": "WS_C", "env": "WS_C", "state": "missing"}
]`
		code, out := f.run(args...)
		f.refused(code, out, "on the Mac, give each input its value by ws macos secrets set NAME")
		for _, want := range []string{
			"secrets: the input WS_B is empty: B, as ubuntu/roles/b/README.md says\n", "secrets: the input WS_C is missing\n",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("the task prints no %q:\n%s", want, out)
			}
		}
		if strings.Contains(out, "WS_A") {
			t.Errorf("the task names an input with a value:\n%s", out)
		}
		if got := f.log("ws"); got != "" {
			t.Errorf("ws ran %q, want the refusal first", got)
		}
	}
}

// A state that does not read is no empty list.
func TestTaskStopsWhereTheInputsStateFails(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.env["FAKE_INPUTS_STATUS"] = "1"
	code, out := f.run()
	f.refused(code, out, "cannot read the state of the inputs")
}

// Each exec of fnox takes the names that ws printed, so no command gets a secret that ws left out.
func TestTaskGivesEachCommandTheDeclaredInputsAlone(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if code, out := f.run(); code != 0 {
		t.Fatalf("the task exits %d, want 0:\n%s", code, out)
	}
	if got, want := f.log("check"), f.clone()+" key=none held=0\n"; got != want {
		t.Errorf("ws checked %q, want %q: before the fleet key opens, and after the deploy key goes", got, want)
	}
	ran := 0
	for line := range strings.Lines(f.log("fnox")) {
		if !strings.HasPrefix(line, "argv=") {
			continue
		}
		ran++
		if want := "argv=--if-missing error exec --only WS_A,WS_B -- "; !strings.HasPrefix(line, want) {
			t.Errorf("fnox ran %q, want %q first", line, want)
		}
	}
	if ran == 0 {
		t.Error("fnox ran no command")
	}
}

// Each command gets an input that the repository lacks as an empty one, over a value of the
// caller's, and fnox's --only never names it. A plan says so too.
func TestTaskCountsAMissingInputAsEmpty(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{nil, {"plan", "--detailed-exitcode"}} {
		f := newFixture(t)
		f.env["FAKE_NAMES"], f.env["WS_C"] = `WS_A,WS_B\nWS_C,WS_D\n`, "stale"
		code, out := f.run(args...)
		if code != 0 {
			t.Fatalf("the task with %q exits %d, want 0:\n%s", args, code, out)
		}
		for _, name := range []string{"WS_C", "WS_D"} {
			if want := "secrets: the repository lacks the input " + name + ": it counts as empty\n"; !strings.Contains(out, want) {
				t.Errorf("the task with %q prints no %q:\n%s", args, want, out)
			}
		}
		for line := range strings.Lines(f.log("fnox")) {
			if strings.HasPrefix(line, "argv=") && !strings.Contains(line, " --only WS_A,WS_B -- ") {
				t.Errorf("fnox ran %q, want --only with the file's inputs alone", line)
			}
			if strings.HasPrefix(line, "missing=") && line != "missing=,\n" {
				t.Errorf("fnox's command gets %q, want both inputs set and empty", line)
			}
		}
		if f.log("mise") == "" {
			t.Errorf("the task with %q ran no bootstrap", args)
		}
	}
}

// A required input that the repository lacks is empty to mise, and stops the run with its page.
func TestTaskRefusesAMissingInputThatIsRequired(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.env["FAKE_NAMES"] = `WS_A,WS_B\nWS_C\n`
	f.env["FAKE_INPUTS"] = `[{"name": "WS_C", "env": "WS_C", "state": "empty", "description": "C, as ubuntu/c.md#c says"}]`
	code, out := f.run()
	f.refused(code, out, "secrets: the repository lacks the input WS_C: it counts as empty\n"+
		"secrets: the input WS_C is empty: C, as ubuntu/c.md#c says\n")
}

// A repository that holds each input leaves the second line empty, and the run says nothing of it.
func TestTaskNamesNoMissingInputWhereNoneIs(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	code, out := f.run()
	if code != 0 || strings.Contains(out, "lacks") {
		t.Errorf("the task exits %d, want 0 and no missing input:\n%s", code, out)
	}
	if got := f.log("fnox"); !strings.Contains(got, "missing=unset,unset\n") {
		t.Errorf("fnox's command gets an input that ws never named:\n%s", got)
	}
}
