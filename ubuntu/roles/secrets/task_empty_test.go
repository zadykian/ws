package secrets_test

import (
	"os"
	"strings"
	"testing"
)

// emptyStates is mise's status of three optional inputs, each available, and of a required one. The
// password's empty value leaves nothing off, so it has no description.
const emptyStates = `[
  {"name": "WS_A", "env": "WS_A", "state": "available", "description": "A, as ubuntu/a.md#a says"},
  {"name": "WS_B", "env": "WS_B", "state": "available", "description": "the alerts"},
  {"name": "WS_C", "env": "WS_C", "state": "available", "description": "git's tokens"},
  {"name": "WS_PASSWORD", "env": "WS_PASSWORD", "state": "available"}
]`

// emptied returns the list of the empty inputs, and whether the file stands.
func (f *fixture) emptied() (string, bool) {
	f.t.Helper()
	text, err := os.ReadFile(f.prefix + hostEmpty)
	if err != nil && !os.IsNotExist(err) {
		f.t.Fatal(err)
	}
	return string(text), err == nil
}

// A full run alone writes the list, with the part that each empty input leaves off. A plan and the
// timer's run that finds nothing moved keep it.
func TestTaskListsTheEmptyInputsOfAFullRun(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.env["FAKE_INPUTS"], f.env["FAKE_EMPTY"] = emptyStates, `WS_C\nWS_PASSWORD\nWS_B\n`
	if code, out := f.run("plan", "--detailed-exitcode"); code != 0 {
		t.Fatalf("the plan exits %d:\n%s", code, out)
	}
	if text, stands := f.emptied(); stands {
		t.Errorf("a plan wrote the list %q", text)
	}
	if fnox := f.log("fnox"); strings.Contains(fnox, "secrets empty") {
		t.Errorf("a plan asked for the empty inputs:\n%s", fnox)
	}
	if code, out := f.run(); code != 0 {
		t.Fatalf("the run exits %d:\n%s", code, out)
	}
	want := "WS_B\tthe alerts\nWS_C\tgit's tokens\n"
	if text, _ := f.emptied(); text != want {
		t.Errorf("the run lists %q, want %q", text, want)
	}
	f.env["FAKE_EMPTY"] = ""
	f.env["WS_SECRETS_IF_MOVED"] = "1"
	if code, out := f.run(); code != 0 || !strings.Contains(out, "nothing moved") {
		t.Fatalf("the skipped run exits %d, want 0 and nothing moved:\n%s", code, out)
	}
	if code, out := f.run("plan"); code != 0 {
		t.Fatalf("the second plan exits %d:\n%s", code, out)
	}
	if text, _ := f.emptied(); text != want {
		t.Errorf("a skipped run and a plan left the list %q, want %q kept", text, want)
	}
	delete(f.env, "WS_SECRETS_IF_MOVED")
	if code, out := f.run(); code != 0 {
		t.Fatalf("the run with every value exits %d:\n%s", code, out)
	}
	if text, stands := f.emptied(); text != "" || !stands {
		t.Errorf("a run with every value lists %q, standing %v; want an empty file", text, stands)
	}
}

// A failed bootstrap writes neither the list nor ran, so the timer's next run is a full one. The list
// goes before ran: where it cannot be written, ran keeps its commit out too.
func TestTaskWritesTheListBeforeRan(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.env["FAKE_INPUTS"], f.env["FAKE_EMPTY"], f.env["FAKE_STATUS"] = emptyStates, `WS_B\n`, "1"
	if code, out := f.run(); code != 1 {
		t.Fatalf("the task exits %d, want the bootstrap's 1:\n%s", code, out)
	}
	if text, stands := f.emptied(); stands {
		t.Errorf("a failed run wrote the list %q", text)
	}
	delete(f.env, "FAKE_STATUS")
	if err := os.Mkdir(f.prefix+hostEmpty+".tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	if code, out := f.run(); code == 0 {
		t.Errorf("the task exits 0 where the list cannot be written:\n%s", out)
	}
	if _, err := os.Stat(f.prefix + hostRan); err == nil {
		t.Error("ran stands without the list")
	}
}

// A list that does not read stops the run before any change, as an empty one would say that each
// input has a value.
func TestTaskStopsWhereTheEmptyInputsDoNotRead(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.env["FAKE_EMPTY_STATUS"] = "1"
	code, out := f.run()
	f.refused(code, out, "ws ubuntu host secrets empty failed")
	if got := f.log("ws"); got != "" {
		t.Errorf("ws ran %q after the failure, want no write of the VPN's values", got)
	}
}
