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
		f.refused(code, out, "macos/runbook.md#the-secrets")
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
