package claudecfg

import (
	"encoding/json/jsontext"
	"slices"
	"strings"
	"testing"
)

// A key of top takes its value, in its place where the file has it and at the end where not, and
// the change names it. Every other key keeps its place and its value.
func TestHoldKeys(t *testing.T) {
	top := map[string]jsontext.Value{"cleanupPeriodDays": jsontext.Value("90")}
	env := "\"env\": {\n    \"A\": \"1\"\n  }"
	cases := []struct {
		name, in, want string
		changed        []string
	}{
		{"adds", `{"env":{"A":"1"}}`, "{\n  " + env + ",\n  \"cleanupPeriodDays\": 90\n}\n", []string{"cleanupPeriodDays=90"}},
		{"replaces", `{"cleanupPeriodDays":30,"env":{"A":"1"}}`, "{\n  \"cleanupPeriodDays\": 90,\n  " + env + "\n}\n",
			[]string{"cleanupPeriodDays=90"}},
		{"same", `{"cleanupPeriodDays": 90, "env":{"A":"1"}}`, "{\n  \"cleanupPeriodDays\": 90,\n  " + env + "\n}\n", nil},
		{"empty", "", "{\n  \"cleanupPeriodDays\": 90\n}\n", []string{"cleanupPeriodDays=90"}},
	}
	for _, c := range cases {
		got, changed, err := holdKeys([]byte(c.in), top)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if string(got) != c.want {
			t.Errorf("%s: got\n%s\nwant\n%s", c.name, got, c.want)
		}
		if !slices.Equal(changed, c.changed) {
			t.Errorf("%s: changed %q, want %q", c.name, changed, c.changed)
		}
	}
}

func TestHoldKeysRefusesOtherShapes(t *testing.T) {
	for _, in := range []string{`[]`, `{} x`, `{`} {
		if _, _, err := holdKeys([]byte(in), held); err == nil {
			t.Errorf("%q: no error", in)
		}
	}
}

// hold sets both caps in env at the count, as strings, whatever env had, and keeps every other key
// of env and of the file in its place. It names each cap it changed by its path.
func TestHoldSetsTheCapsAtTheCores(t *testing.T) {
	const sub, flow = "CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS", "CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS"
	both := func(n string) []string { return []string{"env." + sub + "=" + n, "env." + flow + "=" + n} }
	cases := []struct {
		name, in string
		cores    int
		want     string
		changed  []string
	}{
		{"no env", `{"cleanupPeriodDays":90,"a":1}`, 4,
			`{"cleanupPeriodDays":90,"a":1,"env":{"` + sub + `":"4","` + flow + `":"4"}}`, both("4")},
		{"other env keys", `{"env":{"OTEL":"x"},"cleanupPeriodDays":90,"b":2}`, 4,
			`{"env":{"OTEL":"x","` + sub + `":"4","` + flow + `":"4"},"cleanupPeriodDays":90,"b":2}`, both("4")},
		{"another value", `{"env":{"` + flow + `":8,"OTEL":"x","` + sub + `":"8"},"cleanupPeriodDays":90}`, 1,
			`{"env":{"` + flow + `":"1","OTEL":"x","` + sub + `":"1"},"cleanupPeriodDays":90}`,
			[]string{"env." + flow + "=1", "env." + sub + "=1"}},
		{"a large count", `{"env":{"` + sub + `":"8","` + flow + `":"8"},"cleanupPeriodDays":90}`, 512,
			`{"env":{"` + sub + `":"512","` + flow + `":"512"},"cleanupPeriodDays":90}`, both("512")},
		{"same", `{"env":{"` + sub + `":"6","` + flow + `":"6"},"cleanupPeriodDays":90}`, 6,
			`{"env":{"` + sub + `":"6","` + flow + `":"6"},"cleanupPeriodDays":90}`, nil},
		{"the days too", `{"cleanupPeriodDays":7,"env":{"` + sub + `":"2","` + flow + `":"2"}}`, 2,
			`{"cleanupPeriodDays":90,"env":{"` + sub + `":"2","` + flow + `":"2"}}`, []string{"cleanupPeriodDays=90"}},
	}
	for _, c := range cases {
		got, changed, err := hold([]byte(c.in), c.cores)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		compact := jsontext.Value(strings.TrimSpace(string(got)))
		if err := compact.Compact(); err != nil || string(compact) != c.want {
			t.Errorf("%s: got %s, want %s (%v)", c.name, compact, c.want, err)
		}
		if !slices.Equal(changed, c.changed) {
			t.Errorf("%s: changed %q, want %q", c.name, changed, c.changed)
		}
		if again, changed, err := hold(got, c.cores); err != nil || len(changed) != 0 || string(again) != string(got) {
			t.Errorf("%s: a second hold changed %q (%v)", c.name, changed, err)
		}
	}
}

func TestHoldRefusesAnEnvOfAnotherShape(t *testing.T) {
	if _, _, err := hold([]byte(`{"env":["A"]}`), 4); err == nil {
		t.Error("no error")
	}
}
