package claudecfg

import (
	"reflect"
	"strings"
	"testing"
)

func TestAddMissing(t *testing.T) {
	t.Parallel()
	want := `{"permissions":{"allow":["Read","Edit"],"deny":["X"]},"model":"opus","autoCompactEnabled":true}`
	cases := []struct {
		name, in, want string
		changed        []string
	}{
		{"empty", "",
			"{\n  \"permissions\": {\n    \"allow\": [\n      \"Read\",\n      \"Edit\"\n    ],\n    \"deny\": [\n      \"X\"\n    ]\n  },\n" +
				"  \"model\": \"opus\",\n  \"autoCompactEnabled\": true\n}\n",
			[]string{"permissions.allow", "permissions.deny", "model", "autoCompactEnabled"}},
		// The user's values stay, a rule of theirs and another key's place too.
		{"keeps the user's", `{"model":"sonnet","hooks":{"SessionStart":[]},"permissions":{"allow":["Bash(ls:*)","Read"]},"autoCompactEnabled":false}`,
			"{\n  \"model\": \"sonnet\",\n  \"hooks\": {\n    \"SessionStart\": []\n  },\n  \"permissions\": {\n    \"allow\": [\n" +
				"      \"Bash(ls:*)\",\n      \"Read\",\n      \"Edit\"\n    ],\n    \"deny\": [\n      \"X\"\n    ]\n  },\n" +
				"  \"autoCompactEnabled\": false\n}\n",
			[]string{"permissions.allow", "permissions.deny"}},
		{"whole", "{\"permissions\":{\"deny\":[\"X\"],\"allow\":[\"Edit\",\"Read\"]},\"model\":\"opus\",\"autoCompactEnabled\":true}",
			"{\n  \"permissions\": {\n    \"deny\": [\n      \"X\"\n    ],\n    \"allow\": [\n      \"Edit\",\n      \"Read\"\n    ]\n  },\n" +
				"  \"model\": \"opus\",\n  \"autoCompactEnabled\": true\n}\n",
			nil},
	}
	for _, c := range cases {
		got, changed, err := addMissing([]byte(c.in), []byte(want))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if string(got) != c.want {
			t.Errorf("%s: got\n%s\nwant\n%s", c.name, got, c.want)
		}
		if !reflect.DeepEqual(changed, c.changed) {
			t.Errorf("%s: changed %q, want %q", c.name, changed, c.changed)
		}
	}
}

// An object the file lacks is named by its keys' paths, as env.NAME, so that --check names each key
// it adds. An empty one is named by its own.
func TestAddMissingNamesANewObjectByItsKeys(t *testing.T) {
	t.Parallel()
	_, changed, err := addMissing([]byte(`{"env":{"A":"1"}}`), []byte(`{"env":{"B":"2"},"worktree":{"baseRef":"fresh"},"x":{}}`))
	if want := []string{"env.B", "worktree.baseRef", "x"}; err != nil || !reflect.DeepEqual(changed, want) {
		t.Fatalf("changed %q %v, want %q", changed, err, want)
	}
}

// A rule matches by its JSON value, so an escape of the same text adds no second one.
func TestAddMissingMatchesAnEntryByValue(t *testing.T) {
	t.Parallel()
	_, changed, err := addMissing([]byte(`{"allow":["Bash(ls:*)"]}`), []byte(`{"allow":["Bash(ls:*)"]}`))
	if err != nil || changed != nil {
		t.Fatalf("%q %v", changed, err)
	}
}

// The error names the key, never its value, which may be a token.
func TestAddMissingRefusesOtherShapes(t *testing.T) {
	t.Parallel()
	want := []byte(`{"permissions":{"allow":["Read"]}}`)
	for in, msg := range map[string]string{
		`[]`:                              "is not a JSON object",
		`{"permissions":"secret"}`:        "permissions is not a JSON object",
		`{"permissions":{"allow":"sec"}}`: "permissions.allow is not a JSON array",
		`{"permissions":{}} x`:            "text after the JSON object",
		`{"permissions":{}} {}`:           "text after the JSON object",
		`{`:                               "",
		`{"model":"a","model":"b"}`:       "",
		`{"permissions":{"allow":[1,]}}`:  "",
	} {
		_, _, err := addMissing([]byte(in), want)
		switch {
		case err == nil:
			t.Errorf("%q: no error", in)
		case !strings.Contains(err.Error(), msg) || strings.Contains(err.Error(), "%!"):
			t.Errorf("%q: %v, want %q", in, err, msg)
		case strings.Contains(err.Error(), "sec"):
			t.Errorf("%q: the error shows a value: %v", in, err)
		}
	}
}
