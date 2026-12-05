package claudecfg

import (
	"encoding/json/jsontext"
	"slices"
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
